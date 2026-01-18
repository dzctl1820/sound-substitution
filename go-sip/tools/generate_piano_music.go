package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

func main() {
	sampleRate := 8000
	duration := 20 // 20 秒

	// 钢琴音符频率 (C大调音阶 + 简单旋律)
	// C4, D4, E4, F4, G4, A4, B4, C5
	notes := []struct {
		freq     float64
		duration float64 // 秒
	}{
		{261.63, 0.5}, // C4
		{293.66, 0.5}, // D4
		{329.63, 0.5}, // E4
		{349.23, 0.5}, // F4
		{392.00, 1.0}, // G4 (长音)
		{392.00, 0.5}, // G4
		{349.23, 0.5}, // F4
		{329.63, 0.5}, // E4
		{293.66, 0.5}, // D4
		{261.63, 1.0}, // C4 (长音)
		
		// 重复旋律
		{329.63, 0.5}, // E4
		{349.23, 0.5}, // F4
		{392.00, 0.5}, // G4
		{440.00, 0.5}, // A4
		{493.88, 1.0}, // B4 (长音)
		{440.00, 0.5}, // A4
		{392.00, 0.5}, // G4
		{349.23, 0.5}, // F4
		{329.63, 0.5}, // E4
		{293.66, 0.5}, // D4
		{261.63, 1.5}, // C4 (长音)
		
		// 和弦结尾
		{261.63, 0.3}, // C4
		{329.63, 0.3}, // E4
		{392.00, 0.3}, // G4
		{523.25, 2.0}, // C5 (长音结尾)
	}

	totalSamples := sampleRate * duration
	data := make([]int16, totalSamples)

	currentSample := 0
	
	for _, note := range notes {
		noteSamples := int(note.duration * float64(sampleRate))
		
		// 确保不超出总长度
		if currentSample+noteSamples > totalSamples {
			noteSamples = totalSamples - currentSample
		}
		
		// 生成音符（带 ADSR 包络）
		for i := 0; i < noteSamples; i++ {
			if currentSample+i >= totalSamples {
				break
			}
			
			t := float64(i) / float64(sampleRate)
			noteDuration := note.duration
			
			// ADSR 包络（模拟钢琴音色）
			var envelope float64
			attackTime := 0.01  // 10ms 快速起音
			decayTime := 0.1    // 100ms 衰减
			sustainLevel := 0.6 // 60% 持续音量
			releaseTime := 0.2  // 200ms 释放
			
			if t < attackTime {
				// Attack
				envelope = t / attackTime
			} else if t < attackTime+decayTime {
				// Decay
				decayProgress := (t - attackTime) / decayTime
				envelope = 1.0 - (1.0-sustainLevel)*decayProgress
			} else if t < noteDuration-releaseTime {
				// Sustain
				envelope = sustainLevel
			} else {
				// Release
				releaseProgress := (t - (noteDuration - releaseTime)) / releaseTime
				envelope = sustainLevel * (1.0 - releaseProgress)
			}
			
			// 生成正弦波（基频）
			sample := math.Sin(2 * math.Pi * note.freq * t)
			
			// 添加泛音（模拟钢琴音色）
			sample += 0.3 * math.Sin(2 * math.Pi * note.freq * 2 * t) // 2次谐波
			sample += 0.15 * math.Sin(2 * math.Pi * note.freq * 3 * t) // 3次谐波
			sample += 0.08 * math.Sin(2 * math.Pi * note.freq * 4 * t) // 4次谐波
			
			// 应用包络和音量
			sample = sample * envelope * 0.4 // 40% 总音量
			
			// 转换为 int16
			data[currentSample+i] = int16(sample * 32767)
		}
		
		currentSample += noteSamples
		
		if currentSample >= totalSamples {
			break
		}
	}

	// 创建 WAV 文件
	file, err := os.Create("static/music/music.wav")
	if err != nil {
		fmt.Printf("创建文件失败: %v\n", err)
		return
	}
	defer file.Close()

	// 写入 WAV 头
	writeWAVHeader(file, sampleRate, 1, 16, totalSamples)

	// 写入 PCM 数据
	for _, sample := range data {
		binary.Write(file, binary.LittleEndian, sample)
	}

	fmt.Printf("✓ 已生成 music.wav\n")
	fmt.Printf("  格式: WAV PCM\n")
	fmt.Printf("  采样率: %d Hz\n", sampleRate)
	fmt.Printf("  声道: 1 (单声道)\n")
	fmt.Printf("  位深: 16-bit\n")
	fmt.Printf("  时长: %d 秒\n", duration)
	fmt.Printf("  音符数: %d\n", len(notes))
}

func writeWAVHeader(file *os.File, sampleRate, channels, bitsPerSample, numSamples int) {
	dataSize := numSamples * channels * (bitsPerSample / 8)

	// RIFF header
	file.Write([]byte("RIFF"))
	binary.Write(file, binary.LittleEndian, uint32(36+dataSize))
	file.Write([]byte("WAVE"))

	// fmt chunk
	file.Write([]byte("fmt "))
	binary.Write(file, binary.LittleEndian, uint32(16))                                    // chunk size
	binary.Write(file, binary.LittleEndian, uint16(1))                                     // audio format (PCM)
	binary.Write(file, binary.LittleEndian, uint16(channels))                              // channels
	binary.Write(file, binary.LittleEndian, uint32(sampleRate))                            // sample rate
	binary.Write(file, binary.LittleEndian, uint32(sampleRate*channels*bitsPerSample/8))  // byte rate
	binary.Write(file, binary.LittleEndian, uint16(channels*bitsPerSample/8))             // block align
	binary.Write(file, binary.LittleEndian, uint16(bitsPerSample))                         // bits per sample

	// data chunk
	file.Write([]byte("data"))
	binary.Write(file, binary.LittleEndian, uint32(dataSize))
}
