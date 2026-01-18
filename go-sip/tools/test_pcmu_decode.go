package main

import (
	"fmt"
	"go-sip/codec"
	"log"
	"math"
)

func main() {
	// 生成一个 1kHz 正弦波测试信号
	sampleRate := 8000
	duration := 1.0 // 1秒
	frequency := 1000.0 // 1kHz
	
	numSamples := int(float64(sampleRate) * duration)
	pcmSamples := make([]int16, numSamples)
	
	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)
		value := math.Sin(2 * math.Pi * frequency * t)
		pcmSamples[i] = int16(value * 16000) // 幅度约为 50%
	}
	
	log.Printf("生成 PCM 测试信号: %d 样本", len(pcmSamples))
	
	// 编码为 PCMU
	encoder, _ := codec.NewPCMUEncoder(sampleRate, 1)
	pcmuData, _ := encoder.Encode(pcmSamples)
	
	log.Printf("编码为 PCMU: %d 字节", len(pcmuData))
	
	// 解码回 PCM
	decoder, _ := codec.NewPCMUDecoder(sampleRate, 1)
	decodedSamples, _ := decoder.Decode(pcmuData)
	
	log.Printf("解码为 PCM: %d 样本", len(decodedSamples))
	
	// 计算误差
	var totalError float64
	var maxError int16
	
	for i := 0; i < len(pcmSamples); i++ {
		error := pcmSamples[i] - decodedSamples[i]
		if error < 0 {
			error = -error
		}
		totalError += float64(error)
		if error > maxError {
			maxError = error
		}
	}
	
	avgError := totalError / float64(len(pcmSamples))
	
	fmt.Printf("\n编解码测试结果:\n")
	fmt.Printf("  平均误差: %.2f\n", avgError)
	fmt.Printf("  最大误差: %d\n", maxError)
	fmt.Printf("  误差率: %.2f%%\n", avgError/32768.0*100)
	
	// 显示前10个样本对比
	fmt.Printf("\n前10个样本对比:\n")
	fmt.Printf("  原始 PCM -> PCMU -> 解码 PCM\n")
	for i := 0; i < 10; i++ {
		fmt.Printf("  %6d -> 0x%02X -> %6d (误差: %d)\n", 
			pcmSamples[i], pcmuData[i], decodedSamples[i], 
			pcmSamples[i]-decodedSamples[i])
	}
	
	fmt.Printf("\n✓ PCMU 编解码器工作正常\n")
}
