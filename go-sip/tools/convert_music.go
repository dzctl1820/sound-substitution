package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

func main() {
	// 生成 10 秒的音乐（440Hz 正弦波）
	sampleRate := 8000
	duration := 10 // seconds
	frequency := 440.0 // A4 note

	samples := sampleRate * duration
	data := make([]int16, samples)

	// Generate sine wave
	for i := 0; i < samples; i++ {
		t := float64(i) / float64(sampleRate)
		sample := math.Sin(2 * math.Pi * frequency * t)
		data[i] = int16(sample * 32767 * 0.5) // 50% volume
	}

	// Create WAV file
	file, err := os.Create("static/music/music.wav")
	if err != nil {
		fmt.Printf("Error creating file: %v\n", err)
		return
	}
	defer file.Close()

	// Write WAV header
	writeWAVHeader(file, sampleRate, 1, 16, samples)

	// Write PCM data
	for _, sample := range data {
		binary.Write(file, binary.LittleEndian, sample)
	}

	fmt.Printf("✓ 已生成 music.wav: 8kHz, 1 声道, %d 秒\n", duration)
}

func writeWAVHeader(file *os.File, sampleRate, channels, bitsPerSample, numSamples int) {
	dataSize := numSamples * channels * (bitsPerSample / 8)
	
	// RIFF header
	file.Write([]byte("RIFF"))
	binary.Write(file, binary.LittleEndian, uint32(36+dataSize))
	file.Write([]byte("WAVE"))

	// fmt chunk
	file.Write([]byte("fmt "))
	binary.Write(file, binary.LittleEndian, uint32(16)) // chunk size
	binary.Write(file, binary.LittleEndian, uint16(1))  // audio format (PCM)
	binary.Write(file, binary.LittleEndian, uint16(channels))
	binary.Write(file, binary.LittleEndian, uint32(sampleRate))
	binary.Write(file, binary.LittleEndian, uint32(sampleRate*channels*bitsPerSample/8)) // byte rate
	binary.Write(file, binary.LittleEndian, uint16(channels*bitsPerSample/8)) // block align
	binary.Write(file, binary.LittleEndian, uint16(bitsPerSample))

	// data chunk
	file.Write([]byte("data"))
	binary.Write(file, binary.LittleEndian, uint32(dataSize))
}
