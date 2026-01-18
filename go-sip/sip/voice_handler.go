package sip

import (
	"context"
	"go-sip/ai"
	"go-sip/codec"
	"go-sip/rtp"
	"go-sip/speech"
	"log"
	"sync"
	"time"
)

// VoiceConversationHandler 处理智能语音对话
type VoiceConversationHandler struct {
	dialog        *Dialog
	speechManager *speech.Manager
	aiManager     *ai.Manager
	
	// 音频缓冲
	audioBuffer    []byte
	bufferMutex    sync.Mutex
	bufferDuration time.Duration
	
	// 状态
	isProcessing   bool
	processingMu   sync.Mutex
	
	// 配置
	silenceTimeout time.Duration
	minAudioLength int
	
	// VAD (语音活动检测)
	lastAudioTime  time.Time
	silenceCounter int
	
	// 控制
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewVoiceConversationHandler 创建语音对话处理器
func NewVoiceConversationHandler(dialog *Dialog, speechManager *speech.Manager, aiManager *ai.Manager) *VoiceConversationHandler {
	ctx, cancel := context.WithCancel(context.Background())
	
	return &VoiceConversationHandler{
		dialog:         dialog,
		speechManager:  speechManager,
		aiManager:      aiManager,
		audioBuffer:    make([]byte, 0, 64000), // 增大缓冲区到 8 秒
		bufferDuration: 500 * time.Millisecond,
		silenceTimeout: 800 * time.Millisecond, // 优化：检测到静音后 800ms 就处理
		minAudioLength: 8000, // 优化：减少到 1 秒 @ 8kHz PCMU (原来是 2 秒)
		lastAudioTime:  time.Now(),
		silenceCounter: 0,
		ctx:            ctx,
		cancel:         cancel,
	}
}

// Start 启动语音对话处理
func (h *VoiceConversationHandler) Start() {
	if h.speechManager == nil || !h.speechManager.IsASRInitialized() {
		log.Printf("⚠️  ASR 未初始化，无法启动语音对话")
		return
	}
	
	if h.aiManager == nil || !h.aiManager.IsInitialized() {
		log.Printf("⚠️  AI 未初始化，无法启动语音对话")
		return
	}
	
	log.Printf("🎙️  启动智能语音对话处理器")
	
	// 启动音频处理协程
	h.wg.Add(1)
	go h.processAudioLoop()
}

// Stop 停止语音对话处理
func (h *VoiceConversationHandler) Stop() {
	log.Printf("🛑 停止智能语音对话处理器")
	
	// 先取消 context，停止所有正在进行的操作
	h.cancel()
	
	// 清空音频缓冲区（不再处理剩余音频，加快挂断速度）
	h.bufferMutex.Lock()
	h.audioBuffer = h.audioBuffer[:0]
	h.bufferMutex.Unlock()
	
	// 等待所有协程完成
	h.wg.Wait()
	
	log.Printf("✓ 智能语音对话处理器已停止，资源已清理")
}

// ProcessAudioPacket 处理接收到的音频包
func (h *VoiceConversationHandler) ProcessAudioPacket(audioData []byte) {
	// 注意：接收到的是 PCMU 编码的数据，需要先解码成 PCM
	h.bufferMutex.Lock()
	h.audioBuffer = append(h.audioBuffer, audioData...)
	bufferLen := len(h.audioBuffer)
	
	// 简单的 VAD：检测音频能量
	hasVoice := h.detectVoiceActivity(audioData)
	if hasVoice {
		h.lastAudioTime = time.Now()
		h.silenceCounter = 0
	} else {
		h.silenceCounter++
	}
	h.bufferMutex.Unlock()
	
	// 策略1: 快速触发 - 达到 1.5 秒立即处理
	if bufferLen >= 12000 { // 约 1.5 秒 @ 8kHz PCMU
		h.tryProcessBuffer()
		return
	}
	
	// 策略2: VAD 触发 - 检测到静音且有足够音频
	if bufferLen >= h.minAudioLength && h.silenceCounter >= 40 { // 40包 = 800ms 静音
		log.Printf("🎤 检测到静音，触发处理 (音频: %.2f秒, 静音: %dms)", 
			float64(bufferLen)/8000.0, h.silenceCounter*20)
		h.tryProcessBuffer()
	}
}

// detectVoiceActivity 简单的语音活动检测
func (h *VoiceConversationHandler) detectVoiceActivity(pcmuData []byte) bool {
	if len(pcmuData) == 0 {
		return false
	}
	
	// 计算音频能量（简化版）
	var energy int64
	for _, sample := range pcmuData {
		// PCMU 解码到线性值的简化计算
		val := int64(sample) - 128
		energy += val * val
	}
	
	avgEnergy := energy / int64(len(pcmuData))
	
	// 提高阈值：如果平均能量大于 500，认为有语音
	// 原来的 100 太低，会把噪音当作语音
	threshold := int64(500)
	hasVoice := avgEnergy > threshold
	
	// 每 100 包记录一次能量水平，减少日志刷屏
	if h.silenceCounter%100 == 0 {
		// log.Printf("🔊 音频能量: %d (阈值: %d, 有语音: %v)", avgEnergy, threshold, hasVoice)
	}
	
	return hasVoice
}

// tryProcessBuffer 尝试处理缓冲区
func (h *VoiceConversationHandler) tryProcessBuffer() {
	h.processingMu.Lock()
	if h.isProcessing {
		h.processingMu.Unlock()
		return
	}
	h.isProcessing = true
	h.processingMu.Unlock()
	
	h.wg.Add(1)
	go h.processBufferedAudio()
}

// processBufferedAudio 处理缓冲的音频
func (h *VoiceConversationHandler) processBufferedAudio() {
	defer h.wg.Done()
	defer func() {
		h.processingMu.Lock()
		h.isProcessing = false
		h.processingMu.Unlock()
	}()
	
	// 获取缓冲区数据
	h.bufferMutex.Lock()
	if len(h.audioBuffer) < h.minAudioLength {
		h.bufferMutex.Unlock()
		return
	}
	pcmuData := make([]byte, len(h.audioBuffer))
	copy(pcmuData, h.audioBuffer)
	h.audioBuffer = h.audioBuffer[:0] // 清空缓冲区
	h.bufferMutex.Unlock()
	
	log.Printf("🎤 开始处理音频: %d 字节 PCMU (%.2f 秒)", len(pcmuData), float64(len(pcmuData))/8000.0)
	
	// 优化：并行进行解码和重采样准备
	var pcm16k []byte
	var decodeErr error
	
	// 使用 goroutine 加速处理
	done := make(chan struct{})
	go func() {
		defer close(done)
		
		// 解码 PCMU -> PCM
		decoder, err := codec.NewPCMUDecoder(8000, 1)
		if err != nil {
			decodeErr = err
			return
		}
		
		pcmSamples, err := decoder.Decode(pcmuData)
		if err != nil {
			decodeErr = err
			return
		}
		
		// 计算音频能量并归一化/放大
		var maxAbs int16
		var totalEnergy int64
		for _, sample := range pcmSamples {
			abs := sample
			if abs < 0 {
				abs = -abs
			}
			if abs > maxAbs {
				maxAbs = abs
			}
			totalEnergy += int64(sample) * int64(sample)
		}
		
		avgEnergy := totalEnergy / int64(len(pcmSamples))
		log.Printf("🔊 PCM 音频统计: 最大振幅=%d, 平均能量=%d", maxAbs, avgEnergy)
		
		// 如果音频太小，进行放大（归一化到 -16000 ~ 16000 范围）
		if maxAbs > 0 && maxAbs < 8000 {
			// 计算放大倍数（最大不超过 4 倍）
			amplification := float64(16000) / float64(maxAbs)
			if amplification > 4.0 {
				amplification = 4.0
			}
			
			log.Printf("🔊 音频太小，放大 %.2f 倍", amplification)
			
			for i := range pcmSamples {
				amplified := int32(float64(pcmSamples[i]) * amplification)
				if amplified > 32767 {
					amplified = 32767
				} else if amplified < -32768 {
					amplified = -32768
				}
				pcmSamples[i] = int16(amplified)
			}
		}
		
		// 将 int16 样本转换为字节数组
		audioData := make([]byte, len(pcmSamples)*2)
		for i, sample := range pcmSamples {
			audioData[i*2] = byte(sample & 0xFF)
			audioData[i*2+1] = byte((sample >> 8) & 0xFF)
		}
		
		// 重采样到 16kHz（豆包 ASR 只支持 16kHz）
		pcm16k = codec.ConvertPCMUToPCM16WithResampling(pcmuData, 8000, 16000)
	}()
	
	// 等待处理完成
	<-done
	
	if decodeErr != nil {
		log.Printf("❌ 音频处理失败: %v", decodeErr)
		return
	}
	
	// 1. ASR 识别 - 使用独立的 context,不受通话结束影响
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	
	// 检查 PCM16k 音频质量
	if len(pcm16k) < 2 {
		log.Printf("⚠️  音频数据太短，跳过识别")
		return
	}
	
	// 计算 16kHz PCM 的能量
	var maxAbs int16
	var totalEnergy int64
	sampleCount := len(pcm16k) / 2
	for i := 0; i < sampleCount; i++ {
		low := int16(pcm16k[i*2])
		high := int16(pcm16k[i*2+1])
		sample := high<<8 | low
		
		abs := sample
		if abs < 0 {
			abs = -abs
		}
		if abs > maxAbs {
			maxAbs = abs
		}
		totalEnergy += int64(sample) * int64(sample)
	}
	
	avgEnergy := totalEnergy / int64(sampleCount)
	log.Printf("🔊 16kHz PCM 音频统计: 最大振幅=%d, 平均能量=%d, 样本数=%d", maxAbs, avgEnergy, sampleCount)
	
	// 如果音频能量太低，可能是静音或噪音
	// 降低阈值：放大4倍后的音频，能量约为 200000-300000
	if avgEnergy < 50000 {
		log.Printf("⚠️  音频能量太低 (%d < 50000)，可能是静音，跳过识别", avgEnergy)
		return
	}
	
	log.Printf("✅ 音频质量检查通过，开始 ASR 识别")
	
	format := speech.AudioFormat{
		SampleRate: 16000, // 豆包 ASR 只支持 16kHz
		Channels:   1,
		BitDepth:   16,
		Encoding:   "pcm",
	}
	
	text, err := h.speechManager.Recognize(ctx, pcm16k, format)
	if err != nil {
		log.Printf("❌ ASR 识别失败: %v", err)
		return
	}
	
	if text == "" {
		log.Printf("⚠️  ASR 未识别到内容 (音频长度: %.2f 秒, 能量: %d)", float64(len(pcmuData))/8000.0, avgEnergy)
		return
	}
	
	log.Printf("✓ ASR 识别结果: %s", text)
	
	// 2. AI 对话 - 使用独立的 context
	aiCtx, aiCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer aiCancel()
	
	aiResponse, err := h.aiManager.Chat(aiCtx, text)
	if err != nil {
		log.Printf("❌ AI 对话失败: %v", err)
		return
	}
	
	log.Printf("🤖 AI 回复: %s", aiResponse)
	
	// 3. TTS 合成 - 使用更短的超时时间
	if !h.speechManager.IsTTSInitialized() {
		log.Printf("⚠️  TTS 未初始化，无法合成语音")
		return
	}
	
	// 优化：使用固定的 15 秒超时，足够快
	ttsCtx, ttsCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer ttsCancel()
	
	audioResponse, audioFormat, err := h.speechManager.Synthesize(ttsCtx, aiResponse)
	if err != nil {
		log.Printf("❌ TTS 合成失败: %v", err)
		return
	}
	
	log.Printf("🔊 TTS 合成成功: %d 字节", len(audioResponse))
	
	// 4. 暂停静音包发送器
	if h.dialog.SilenceSenderPause != nil {
		log.Printf("⏸️  暂停静音包以发送 TTS 音频")
		h.dialog.SilenceSenderPause <- true
		// 等待一小段时间确保暂停生效
		time.Sleep(50 * time.Millisecond)
	}
	
	// 5. 发送音频到客户端
	h.sendAudioToClient(audioResponse, audioFormat)
	
	// 6. 恢复静音包发送器
	if h.dialog.SilenceSenderPause != nil {
		log.Printf("▶️  恢复静音包发送器")
		h.dialog.SilenceSenderPause <- false
	}
}

// sendAudioToClient 发送音频到客户端
func (h *VoiceConversationHandler) sendAudioToClient(audioData []byte, format speech.AudioFormat) {
	rtpSession, ok := h.dialog.RTPSession.(*rtp.Session)
	if !ok || rtpSession == nil {
		log.Printf("❌ RTP 会话未初始化")
		return
	}
	
	log.Printf("📤 准备发送音频: %d 字节 (格式: %s, 采样率: %d Hz, 声道: %d)", 
		len(audioData), format.Encoding, format.SampleRate, format.Channels)
	
	// 1. 重采样到 8kHz（如果需要）
	pcm8k := audioData
	if format.SampleRate != 8000 {
		pcm8k = h.resample(audioData, format.SampleRate, 8000, format.Channels)
		log.Printf("🔄 重采样: %d Hz -> 8000 Hz", format.SampleRate)
	}
	
	// 2. 如果是立体声，转换为单声道
	if format.Channels == 2 {
		pcm8k = h.stereoToMono(pcm8k)
		log.Printf("🔄 立体声 -> 单声道")
	}
	
	// 3. 转换为 PCMU
	encoder, _ := codec.NewPCMUEncoder(8000, 1)
	
	// 将字节数组转换为 int16 数组
	pcmSamples := make([]int16, len(pcm8k)/2)
	for i := 0; i < len(pcmSamples); i++ {
		low := int16(pcm8k[i*2])
		high := int16(pcm8k[i*2+1])
		sample := high<<8 | low
		pcmSamples[i] = sample
	}
	
	pcmuData, _ := encoder.Encode(pcmSamples)
	log.Printf("🔄 PCM -> PCMU: %d 字节 -> %d 字节", len(pcm8k), len(pcmuData))
	
	// 4. 分包发送
	h.sendPCMUPackets(rtpSession, pcmuData)
}

// resample 简单的重采样
func (h *VoiceConversationHandler) resample(data []byte, fromRate, toRate int, channels int) []byte {
	if fromRate == toRate {
		return data
	}
	
	sampleSize := 2 * channels
	fromSamples := len(data) / sampleSize
	toSamples := fromSamples * toRate / fromRate
	
	result := make([]byte, toSamples*sampleSize)
	ratio := float64(fromRate) / float64(toRate)
	
	for i := 0; i < toSamples; i++ {
		srcIdx := int(float64(i) * ratio)
		if srcIdx >= fromSamples-1 {
			srcIdx = fromSamples - 1
		}
		
		for ch := 0; ch < channels; ch++ {
			srcOffset := (srcIdx*channels + ch) * 2
			dstOffset := (i*channels + ch) * 2
			
			if srcOffset+1 < len(data) && dstOffset+1 < len(result) {
				result[dstOffset] = data[srcOffset]
				result[dstOffset+1] = data[srcOffset+1]
			}
		}
	}
	
	return result
}

// stereoToMono 立体声转单声道
func (h *VoiceConversationHandler) stereoToMono(data []byte) []byte {
	samples := len(data) / 4
	result := make([]byte, samples*2)
	
	for i := 0; i < samples; i++ {
		leftLow := int16(data[i*4])
		leftHigh := int16(data[i*4+1])
		rightLow := int16(data[i*4+2])
		rightHigh := int16(data[i*4+3])
		
		left := int32(leftHigh<<8 | leftLow)
		right := int32(rightHigh<<8 | rightLow)
		
		if left&0x8000 != 0 {
			left |= ^int32(0xFFFF)
		}
		if right&0x8000 != 0 {
			right |= ^int32(0xFFFF)
		}
		
		mono := (left + right) / 2
		
		result[i*2] = byte(mono & 0xFF)
		result[i*2+1] = byte((mono >> 8) & 0xFF)
	}
	
	return result
}

// sendPCMUPackets 发送 PCMU 数据包
func (h *VoiceConversationHandler) sendPCMUPackets(rtpSession *rtp.Session, pcmuData []byte) {
	packetSize := 160 // 20ms @ 8kHz
	packetsCount := (len(pcmuData) + packetSize - 1) / packetSize
	
	log.Printf("📦 发送 %d 个 RTP 包", packetsCount)
	
	// 检查远程地址
	if rtpSession.RemoteAddr != nil {
		log.Printf("🎯 TTS 音频将发送到: %s", rtpSession.RemoteAddr.String())
	} else {
		log.Printf("❌ 警告：远程地址未设置！")
	}
	
	seqNum := rtpSession.SequenceNum
	timestamp := rtpSession.Timestamp
	
	for i := 0; i < packetsCount; i++ {
		start := i * packetSize
		end := start + packetSize
		if end > len(pcmuData) {
			end = len(pcmuData)
		}
		
		payload := pcmuData[start:end]
		
		packet := &rtp.Packet{
			Header: &rtp.Header{
				Version:      2,
				Padding:      false,
				HasExtension: false,
				CSRCCount:    0,
				Marker:       i == packetsCount-1,
				PayloadType:  0, // PCMU
				SequenceNum:  seqNum,
				Timestamp:    timestamp,
				SSRC:         rtpSession.SSRC,
			},
			Payload: payload,
		}
		
		if err := rtpSession.Send(packet); err != nil {
			log.Printf("❌ 发送 RTP 包失败: %v", err)
			return
		}
		
		seqNum++
		timestamp += 160
		
		time.Sleep(20 * time.Millisecond)
	}
	
	// 更新会话的序列号和时间戳
	rtpSession.SequenceNum = seqNum
	rtpSession.Timestamp = timestamp
	
	log.Printf("✓ 音频发送完成")
}

// processAudioLoop 音频处理循环
func (h *VoiceConversationHandler) processAudioLoop() {
	defer h.wg.Done()
	
	ticker := time.NewTicker(h.bufferDuration)
	defer ticker.Stop()
	
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-ticker.C:
			// 定期检查缓冲区
			h.bufferMutex.Lock()
			bufferLen := len(h.audioBuffer)
			h.bufferMutex.Unlock()
			
			if bufferLen >= h.minAudioLength {
				h.tryProcessBuffer()
			}
		}
	}
}
