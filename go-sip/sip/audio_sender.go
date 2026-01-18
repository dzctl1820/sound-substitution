package sip

import (
	"fmt"
	"go-sip/codec"
	"go-sip/rtp"
	"log"
	"time"
)

// AudioSender 音频发送器
type AudioSender struct {
	rtpSession *rtp.Session
	ssrc       uint32
	seqNum     uint16
	timestamp  uint32
}

// NewAudioSender 创建音频发送器
func NewAudioSender(rtpSession *rtp.Session) *AudioSender {
	return &AudioSender{
		rtpSession: rtpSession,
		ssrc:       rtpSession.SSRC,
		seqNum:     rtpSession.SequenceNum,
		timestamp:  rtpSession.Timestamp,
	}
}

// SendPCMAudio 发送 PCM 音频数据
// audioData: PCM 格式的音频数据
// sampleRate: 采样率
// channels: 声道数
func (s *AudioSender) SendPCMAudio(audioData []byte, sampleRate int, channels int) error {
	// 1. 重采样到 8kHz（如果需要）
	pcm8k := audioData
	if sampleRate != 8000 {
		pcm8k = s.resample(audioData, sampleRate, 8000, channels)
		log.Printf("🔄 重采样: %d Hz -> 8000 Hz", sampleRate)
	}
	
	// 2. 如果是立体声，转换为单声道
	if channels == 2 {
		pcm8k = s.stereoToMono(pcm8k)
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
	return s.sendPCMUPackets(pcmuData)
}

// resample 简单的重采样（线性插值）
func (s *AudioSender) resample(data []byte, fromRate, toRate int, channels int) []byte {
	if fromRate == toRate {
		return data
	}
	
	// 计算样本数
	sampleSize := 2 * channels // 16-bit per sample
	fromSamples := len(data) / sampleSize
	toSamples := fromSamples * toRate / fromRate
	
	result := make([]byte, toSamples*sampleSize)
	ratio := float64(fromRate) / float64(toRate)
	
	for i := 0; i < toSamples; i++ {
		srcPos := float64(i) * ratio
		srcIdx := int(srcPos)
		
		if srcIdx >= fromSamples-1 {
			srcIdx = fromSamples - 1
		}
		
		// 简单复制（不做插值以保持简单）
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
func (s *AudioSender) stereoToMono(data []byte) []byte {
	samples := len(data) / 4 // 2 channels * 2 bytes per sample
	result := make([]byte, samples*2)
	
	for i := 0; i < samples; i++ {
		// 读取左右声道
		leftLow := int16(data[i*4])
		leftHigh := int16(data[i*4+1])
		rightLow := int16(data[i*4+2])
		rightHigh := int16(data[i*4+3])
		
		left := int32(leftHigh<<8 | leftLow)
		right := int32(rightHigh<<8 | rightLow)
		
		// 符号扩展
		if left&0x8000 != 0 {
			left |= ^int32(0xFFFF)
		}
		if right&0x8000 != 0 {
			right |= ^int32(0xFFFF)
		}
		
		// 平均
		mono := (left + right) / 2
		
		// 写入结果
		result[i*2] = byte(mono & 0xFF)
		result[i*2+1] = byte((mono >> 8) & 0xFF)
	}
	
	return result
}

// sendPCMUPackets 发送 PCMU 数据包
func (s *AudioSender) sendPCMUPackets(pcmuData []byte) error {
	// 每个 RTP 包发送 160 字节 (20ms @ 8kHz)
	packetSize := 160
	packetsCount := (len(pcmuData) + packetSize - 1) / packetSize
	
	log.Printf("📦 发送 %d 个 RTP 包", packetsCount)
	
	for i := 0; i < packetsCount; i++ {
		start := i * packetSize
		end := start + packetSize
		if end > len(pcmuData) {
			end = len(pcmuData)
		}
		
		payload := pcmuData[start:end]
		
		// 创建 RTP 包
		packet := &rtp.Packet{
			Header: &rtp.Header{
				Version:     2,
				Padding:     false,
				HasExtension: false,
				CSRCCount:   0,
				Marker:      i == packetsCount-1, // 最后一个包设置 Marker
				PayloadType: 0, // PCMU
				SequenceNum: s.seqNum,
				Timestamp:   s.timestamp,
				SSRC:        s.ssrc,
			},
			Payload: payload,
		}
		
		// 发送
		if err := s.rtpSession.Send(packet); err != nil {
			return fmt.Errorf("发送 RTP 包失败: %w", err)
		}
		
		// 更新序列号和时间戳
		s.seqNum++
		s.timestamp += 160 // 20ms @ 8kHz = 160 samples
		
		// 控制发送速率 (20ms per packet)
		time.Sleep(20 * time.Millisecond)
	}
	
	log.Printf("✓ 音频发送完成")
	return nil
}
