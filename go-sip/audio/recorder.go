package audio

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go-sip/codec"
)

// AudioRecorder 录制来自 RTP 的音频
type AudioRecorder struct {
	decoder     *codec.PCMUDecoder
	file        *os.File
	isRecording bool
	mu          sync.Mutex
	
	// 录制参数
	sampleRate  int
	channels    int
	pcmBuffer   []int16
	
	// 统计信息
	packetsReceived uint64
	samplesWritten  uint64
	startTime       time.Time
}

// NewAudioRecorder 创建新的音频录制器
func NewAudioRecorder() *AudioRecorder {
	return &AudioRecorder{
		sampleRate: 8000,
		channels:   1,
		pcmBuffer:  make([]int16, 0),
	}
}

// StartRecording 开始录制到指定文件
func (r *AudioRecorder) StartRecording(filename string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if r.isRecording {
		return fmt.Errorf("已经在录制中")
	}
	
	// 确保目录存在
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	
	// 创建文件
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("创建文件失败: %w", err)
	}
	
	r.file = file
	
	// 创建 PCMU 解码器
	decoder, err := codec.NewPCMUDecoder(r.sampleRate, r.channels)
	if err != nil {
		file.Close()
		return fmt.Errorf("创建解码器失败: %w", err)
	}
	
	r.decoder = decoder
	
	// 写入 WAV 头（占位符，稍后更新）
	r.writeWAVHeader(0)
	
	r.isRecording = true
	r.packetsReceived = 0
	r.samplesWritten = 0
	r.startTime = time.Now()
	
	log.Printf("✓ 开始录制音频到: %s", filename)
	return nil
}

// ProcessRTPPacket 处理接收到的 RTP 数据包
func (r *AudioRecorder) ProcessRTPPacket(payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if !r.isRecording || r.decoder == nil {
		return nil
	}
	
	// 解码 PCMU 为 PCM
	pcmSamples, err := r.decoder.Decode(payload)
	if err != nil {
		return fmt.Errorf("解码失败: %w", err)
	}
	
	// 写入 PCM 数据到文件
	for _, sample := range pcmSamples {
		if err := binary.Write(r.file, binary.LittleEndian, sample); err != nil {
			return fmt.Errorf("写入样本失败: %w", err)
		}
	}
	
	r.packetsReceived++
	r.samplesWritten += uint64(len(pcmSamples))
	
	// 每 100 个包记录一次
	if r.packetsReceived%100 == 0 {
		duration := time.Since(r.startTime).Seconds()
		log.Printf("📼 录制中: %d 包, %d 样本, %.1f 秒", 
			r.packetsReceived, r.samplesWritten, duration)
	}
	
	return nil
}

// StopRecording 停止录制
func (r *AudioRecorder) StopRecording() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if !r.isRecording {
		return nil
	}
	
	r.isRecording = false
	
	// 更新 WAV 头
	if r.file != nil {
		// 定位到文件开头
		r.file.Seek(0, 0)
		r.writeWAVHeader(int(r.samplesWritten))
		
		// 关闭文件
		r.file.Close()
		r.file = nil
	}
	
	// 关闭解码器
	if r.decoder != nil {
		r.decoder.Close()
		r.decoder = nil
	}
	
	duration := time.Since(r.startTime).Seconds()
	log.Printf("✓ 录制完成: %d 包, %d 样本, %.1f 秒", 
		r.packetsReceived, r.samplesWritten, duration)
	
	return nil
}

// IsRecording 返回是否正在录制
func (r *AudioRecorder) IsRecording() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isRecording
}

// GetStats 返回录制统计信息
func (r *AudioRecorder) GetStats() (packets uint64, samples uint64, duration float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if r.isRecording {
		duration = time.Since(r.startTime).Seconds()
	}
	
	return r.packetsReceived, r.samplesWritten, duration
}

// writeWAVHeader 写入 WAV 文件头
func (r *AudioRecorder) writeWAVHeader(numSamples int) error {
	bitsPerSample := 16
	dataSize := numSamples * r.channels * (bitsPerSample / 8)
	
	// RIFF 头
	r.file.Write([]byte("RIFF"))
	binary.Write(r.file, binary.LittleEndian, uint32(36+dataSize))
	r.file.Write([]byte("WAVE"))
	
	// fmt 块
	r.file.Write([]byte("fmt "))
	binary.Write(r.file, binary.LittleEndian, uint32(16))                                    // 块大小
	binary.Write(r.file, binary.LittleEndian, uint16(1))                                     // 音频格式 (PCM)
	binary.Write(r.file, binary.LittleEndian, uint16(r.channels))                            // 声道数
	binary.Write(r.file, binary.LittleEndian, uint32(r.sampleRate))                          // 采样率
	binary.Write(r.file, binary.LittleEndian, uint32(r.sampleRate*r.channels*bitsPerSample/8)) // 字节率
	binary.Write(r.file, binary.LittleEndian, uint16(r.channels*bitsPerSample/8))           // 块对齐
	binary.Write(r.file, binary.LittleEndian, uint16(bitsPerSample))                         // 位深度
	
	// data 块
	r.file.Write([]byte("data"))
	binary.Write(r.file, binary.LittleEndian, uint32(dataSize))
	
	return nil
}

// GetRecordingFilePath 返回录制文件的默认路径
func GetRecordingFilePath(callID string) string {
	timestamp := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("recording_%s_%s.wav", timestamp, callID[:8])
	return filepath.Join("recordings", filename)
}
