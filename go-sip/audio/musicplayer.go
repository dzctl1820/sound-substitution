package audio

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go-sip/codec"
)

// RTPSender 接口，避免导入循环
type RTPSender interface {
	Send(packet interface{}) error
}

// DialogProvider 接口，用于获取 RTP 地址
type DialogProvider interface {
	GetRemoteRTPAddress() (string, int)
}

// MusicPlayer 在 SIP 通话期间通过 RTP 播放音乐
type MusicPlayer struct {
	wavReader   *WAVReader
	encoder     *codec.PCMUEncoder
	rtpSender   RTPSender
	dialog      DialogProvider
	isPlaying   bool
	stopChan    chan struct{}
	readyChan   chan struct{} // 初始数据包发送完成信号
	mu          sync.Mutex

	// 播放参数
	sampleRate  int
	channels    int
	frameSize   int
	sequenceNum uint16
	timestamp   uint32
	ssrc        uint32 // 此流的 SSRC
}

// NewMusicPlayer 创建新的音乐播放器
func NewMusicPlayer() *MusicPlayer {
	return &MusicPlayer{
		stopChan:  make(chan struct{}),
	}
}

// LoadMusic 加载 WAV 文件用于播放
func (p *MusicPlayer) LoadMusic(filename string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	// 关闭现有读取器
	if p.wavReader != nil {
		p.wavReader.Close()
	}

	// 加载 WAV 文件
	reader, err := NewWAVReader(filename)
	if err != nil {
		return fmt.Errorf("failed to load WAV file: %w", err)
	}

	p.wavReader = reader

	// 验证格式
	sampleRate := reader.GetSampleRate()
	channels := reader.GetChannels()

	if sampleRate != 8000 {
		return fmt.Errorf("unsupported sample rate: %d (required: 8000 for PCMU)", sampleRate)
	}
	if channels != 1 {
		return fmt.Errorf("unsupported channels: %d (required: 1 for PCMU)", channels)
	}

	// 创建 PCMU 编码器
	encoder, err := codec.NewPCMUEncoder(8000, 1)
	if err != nil {
		reader.Close()
		return fmt.Errorf("failed to create PCMU encoder: %w", err)
	}

	if p.encoder != nil {
		// 如果存在旧编码器则关闭
		p.encoder.Close()
	}

	p.encoder = encoder
	p.sampleRate = sampleRate
	p.channels = channels
	p.frameSize = 160 // 8kHz 下 20ms

	return nil
}

// SetRTPSender 设置用于发送音频的 RTP 发送器
func (p *MusicPlayer) SetRTPSender(sender RTPSender) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rtpSender = sender
}

// SetDialog 设置用于获取 RTP 地址的对话提供者
func (p *MusicPlayer) SetDialog(dialog DialogProvider) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dialog = dialog
}

// Play 开始播放
func (p *MusicPlayer) Play() error {
	p.mu.Lock()
	
	if p.isPlaying {
		p.mu.Unlock()
		return fmt.Errorf("already playing")
	}
	if p.wavReader == nil {
		p.mu.Unlock()
		return fmt.Errorf("no music loaded")
	}
	if p.rtpSender == nil {
		p.mu.Unlock()
		return fmt.Errorf("no RTP sender set")
	}
	if p.dialog == nil {
		p.mu.Unlock()
		return fmt.Errorf("no dialog set")
	}

	// 定位到开头
	err := p.wavReader.SeekToBeginning()
	if err != nil {
		p.mu.Unlock()
		return fmt.Errorf("failed to seek to beginning: %w", err)
	}

	// 重置序列号和时间戳，生成新的 SSRC
	p.sequenceNum = 0
	p.timestamp = 0
	p.ssrc = uint32(time.Now().UnixNano() & 0xFFFFFFFF) // 生成随机 SSRC
	
	// 创建新的停止通道并设置播放标志
	p.stopChan = make(chan struct{})
	p.readyChan = make(chan struct{}) // 创建就绪通道
	p.isPlaying = true

	// 在启动 goroutine 之前释放锁以避免死锁
	p.mu.Unlock()

	// 启动播放 goroutine
	go p.playbackLoop()

	// 等待初始数据包发送完成（带超时）
	select {
	case <-p.readyChan:
		return nil
	case <-time.After(500 * time.Millisecond):
		return fmt.Errorf("timeout waiting for initial packets")
	}
}

// Stop 停止播放
func (p *MusicPlayer) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.isPlaying {
		return
	}

	log.Printf("Stopping music playback...")
	p.isPlaying = false
	close(p.stopChan)
}

// IsPlaying 如果当前正在播放则返回 true
func (p *MusicPlayer) IsPlaying() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.isPlaying
}

// GetRTPPacket 为给定数据创建 RTP 数据包
func (p *MusicPlayer) GetRTPPacket(pcmuData []byte, isMarker bool) map[string]interface{} {
	return map[string]interface{}{
		"header": map[string]interface{}{
			"version":      uint8(2),
			"padding":      false,
			"hasExtension": false,
			"csrcCount":    uint8(0),
			"marker":       isMarker,
			"payloadType":  uint8(0), // PCMU (G.711 μ-law)
			"sequenceNum":  p.sequenceNum,
			"timestamp":    p.timestamp,
			"ssrc":         p.ssrc, // 使用生成的 SSRC
		},
		"payload": pcmuData,
	}
}

// playbackLoop 处理音频播放
func (p *MusicPlayer) playbackLoop() {
	frameDuration := 20 * time.Millisecond // 每帧 20ms
	ticker := time.NewTicker(frameDuration)
	defer ticker.Stop()

	// 音频帧的 PCM 缓冲区
	pcmBuffer := make([]int16, p.frameSize*p.channels)

	log.Printf("Playback loop started, sending first packets immediately...")

	// 立即发送前 5 个数据包以建立音频流
	// 这可以防止客户端因"无媒体"超时而挂断
	for i := 0; i < 5; i++ {
		p.sendAudioFrame(pcmBuffer)
	}
	
	// 发出初始数据包已发送的信号
	close(p.readyChan)
	
	log.Printf("Initial packets sent, continuing with timed playback every %v", frameDuration)

	// 持续发送数据包
	for {
		select {
		case <-p.stopChan:
			log.Printf("Playback loop stopped by stop signal")
			return

		case <-ticker.C:
			// 发送前检查是否仍在播放
			p.mu.Lock()
			isPlaying := p.isPlaying
			p.mu.Unlock()
			
			if !isPlaying {
				log.Printf("Playback loop stopped - isPlaying=false")
				return
			}
			
			p.sendAudioFrame(pcmBuffer)
		}
	}
}

// sendAudioFrame 发送单个音频帧
func (p *MusicPlayer) sendAudioFrame(pcmBuffer []int16) {
	p.mu.Lock()
	encoder := p.encoder
	reader := p.wavReader
	sender := p.rtpSender
	dialog := p.dialog
	seqNum := p.sequenceNum
	timestamp := p.timestamp
	isPlaying := p.isPlaying
	p.mu.Unlock()

	// 如果已经停止，立即返回
	if !isPlaying {
		return
	}

	if encoder == nil || reader == nil || sender == nil || dialog == nil {
		log.Printf("ERROR: Playback components not ready (encoder=%v, reader=%v, sender=%v, dialog=%v)", 
			encoder != nil, reader != nil, sender != nil, dialog != nil)
		p.Stop()
		return
	}

	// 读取 PCM 数据
	samplesRead, err := reader.ReadPCM(pcmBuffer)
	if err != nil || samplesRead == 0 {
		// 文件结束或错误 - 循环回到开头
		log.Printf("End of audio file reached (err=%v, samples=%d), looping back to start", err, samplesRead)
		err = reader.SeekToBeginning()
		if err != nil {
			log.Printf("Failed to seek to beginning: %v", err)
			p.Stop()
			return
		}
		// 再次尝试读取
		samplesRead, err = reader.ReadPCM(pcmBuffer)
		if err != nil || samplesRead == 0 {
			log.Printf("Failed to read after seeking: %v", err)
			p.Stop()
			return
		}
	}

	// 编码为 PCMU
	pcmuData, err := encoder.Encode(pcmBuffer[:samplesRead])
	if err != nil {
		log.Printf("Failed to encode PCM to PCMU: %v", err)
		return
	}

	// 创建 RTP 数据包
	isMarker := seqNum == 0
	packet := p.GetRTPPacket(pcmuData, isMarker)

	// 发送 RTP 数据包
	err = sender.Send(packet)
	if err != nil {
		// 如果是 "session is stopped" 错误，静默停止播放
		if strings.Contains(err.Error(), "session is stopped") {
			log.Printf("⚠️  RTP 会话已停止，停止音频播放")
			p.Stop()
			return
		}
		log.Printf("ERROR: Failed to send RTP packet #%d: %v", seqNum, err)
		return
	}

	// 记录前 20 个数据包用于调试，然后每 50 个记录一次
	if seqNum < 20 {
		log.Printf("✓ Sent RTP packet #%d, timestamp=%d, payload=%d bytes, samples=%d, marker=%v", 
			seqNum, timestamp, len(pcmuData), samplesRead, isMarker)
	} else if seqNum%50 == 0 {
		log.Printf("✓ Sent RTP packet #%d, timestamp=%d, payload=%d bytes", 
			seqNum, timestamp, len(pcmuData))
	}

	// 增加计数器
	p.mu.Lock()
	p.sequenceNum++
	p.timestamp += uint32(samplesRead / p.channels) // 时间戳增量（8kHz 下 20ms 为 160 个样本）
	p.mu.Unlock()
}

// Close 关闭音乐播放器并释放资源
func (p *MusicPlayer) Close() {
	p.Stop()

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.wavReader != nil {
		p.wavReader.Close()
		p.wavReader = nil
	}

	if p.encoder != nil {
		p.encoder.Close()
		p.encoder = nil
	}

	log.Printf("Music player closed")
}

// GetMusicFilePath 返回默认音乐文件路径
func GetMusicFilePath() string {
	return filepath.Join("static", "music", "music.wav")
}
