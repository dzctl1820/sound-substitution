package voiceclone

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// ConvertToWAV 将音频数据转换为 WAV 格式
// 支持从 PCM/PCMU 转换为标准 WAV
func ConvertToWAV(audioData []byte, sampleRate, channels, bitsPerSample int) ([]byte, error) {
	// 如果已经是 WAV 格式，直接返回
	if len(audioData) > 4 && string(audioData[0:4]) == "RIFF" {
		return audioData, nil
	}
	
	// 创建 WAV 文件头
	buf := new(bytes.Buffer)
	
	// RIFF header
	buf.WriteString("RIFF")
	binary.Write(buf, binary.LittleEndian, uint32(36+len(audioData))) // ChunkSize
	buf.WriteString("WAVE")
	
	// fmt sub-chunk
	buf.WriteString("fmt ")
	binary.Write(buf, binary.LittleEndian, uint32(16))                                    // Subchunk1Size
	binary.Write(buf, binary.LittleEndian, uint16(1))                                     // AudioFormat (PCM)
	binary.Write(buf, binary.LittleEndian, uint16(channels))                              // NumChannels
	binary.Write(buf, binary.LittleEndian, uint32(sampleRate))                            // SampleRate
	binary.Write(buf, binary.LittleEndian, uint32(sampleRate*channels*bitsPerSample/8))  // ByteRate
	binary.Write(buf, binary.LittleEndian, uint16(channels*bitsPerSample/8))             // BlockAlign
	binary.Write(buf, binary.LittleEndian, uint16(bitsPerSample))                         // BitsPerSample
	
	// data sub-chunk
	buf.WriteString("data")
	binary.Write(buf, binary.LittleEndian, uint32(len(audioData))) // Subchunk2Size
	buf.Write(audioData)
	
	return buf.Bytes(), nil
}

// ConvertPCMUToWAV 将 PCMU (G.711 μ-law) 转换为 WAV (PCM)
func ConvertPCMUToWAV(pcmuData []byte, sampleRate int) ([]byte, error) {
	// PCMU 解码为 PCM
	pcmData := make([]byte, len(pcmuData)*2) // 16-bit PCM
	
	for i, ulaw := range pcmuData {
		sample := ulawToPCM(ulaw)
		binary.LittleEndian.PutUint16(pcmData[i*2:], uint16(sample))
	}
	
	// 转换为 WAV
	return ConvertToWAV(pcmData, sampleRate, 1, 16)
}

// ulawToPCM μ-law 解码为 PCM
func ulawToPCM(ulaw byte) int16 {
	// μ-law 解码表
	ulawTable := []int16{
		-32124, -31100, -30076, -29052, -28028, -27004, -25980, -24956,
		-23932, -22908, -21884, -20860, -19836, -18812, -17788, -16764,
		-15996, -15484, -14972, -14460, -13948, -13436, -12924, -12412,
		-11900, -11388, -10876, -10364, -9852, -9340, -8828, -8316,
		-7932, -7676, -7420, -7164, -6908, -6652, -6396, -6140,
		-5884, -5628, -5372, -5116, -4860, -4604, -4348, -4092,
		-3900, -3772, -3644, -3516, -3388, -3260, -3132, -3004,
		-2876, -2748, -2620, -2492, -2364, -2236, -2108, -1980,
		-1884, -1820, -1756, -1692, -1628, -1564, -1500, -1436,
		-1372, -1308, -1244, -1180, -1116, -1052, -988, -924,
		-876, -844, -812, -780, -748, -716, -684, -652,
		-620, -588, -556, -524, -492, -460, -428, -396,
		-372, -356, -340, -324, -308, -292, -276, -260,
		-244, -228, -212, -196, -180, -164, -148, -132,
		-120, -112, -104, -96, -88, -80, -72, -64,
		-56, -48, -40, -32, -24, -16, -8, 0,
		32124, 31100, 30076, 29052, 28028, 27004, 25980, 24956,
		23932, 22908, 21884, 20860, 19836, 18812, 17788, 16764,
		15996, 15484, 14972, 14460, 13948, 13436, 12924, 12412,
		11900, 11388, 10876, 10364, 9852, 9340, 8828, 8316,
		7932, 7676, 7420, 7164, 6908, 6652, 6396, 6140,
		5884, 5628, 5372, 5116, 4860, 4604, 4348, 4092,
		3900, 3772, 3644, 3516, 3388, 3260, 3132, 3004,
		2876, 2748, 2620, 2492, 2364, 2236, 2108, 1980,
		1884, 1820, 1756, 1692, 1628, 1564, 1500, 1436,
		1372, 1308, 1244, 1180, 1116, 1052, 988, 924,
		876, 844, 812, 780, 748, 716, 684, 652,
		620, 588, 556, 524, 492, 460, 428, 396,
		372, 356, 340, 324, 308, 292, 276, 260,
		244, 228, 212, 196, 180, 164, 148, 132,
		120, 112, 104, 96, 88, 80, 72, 64,
		56, 48, 40, 32, 24, 16, 8, 0,
	}
	
	return ulawTable[ulaw]
}

// LoadAudioFile 加载音频文件并转换为 WAV
func LoadAudioFile(filename string) ([]byte, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}
	
	// 检查文件格式
	if len(data) > 4 && string(data[0:4]) == "RIFF" {
		// 已经是 WAV 格式
		return data, nil
	}
	
	// 假设是 PCM 数据，转换为 WAV
	return ConvertToWAV(data, 8000, 1, 16)
}

// SaveWAVFile 保存 WAV 文件
func SaveWAVFile(filename string, wavData []byte) error {
	return os.WriteFile(filename, wavData, 0644)
}

// ConvertRecordingToWAV 将录音文件转换为适合训练的 WAV 格式
// 录音通常是 PCMU 8kHz，需要转换为 16kHz 或 24kHz PCM
func ConvertRecordingToWAV(recordingPath string, targetSampleRate int) ([]byte, error) {
	// 读取录音文件
	data, err := os.ReadFile(recordingPath)
	if err != nil {
		return nil, fmt.Errorf("读取录音失败: %w", err)
	}
	
	// 检查是否是 WAV 文件
	if len(data) > 44 && string(data[0:4]) == "RIFF" {
		// 解析 WAV 头
		wavData, err := parseWAV(data)
		if err != nil {
			return nil, err
		}
		
		// 如果采样率已经符合要求，直接返回
		if wavData.SampleRate == targetSampleRate {
			return data, nil
		}
		
		// 重采样
		return resampleWAV(wavData, targetSampleRate)
	}
	
	// 假设是原始 PCMU 数据
	return ConvertPCMUToWAV(data, targetSampleRate)
}

// WAVData WAV 文件数据结构
type WAVData struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
	AudioData     []byte
}

// parseWAV 解析 WAV 文件
func parseWAV(data []byte) (*WAVData, error) {
	if len(data) < 44 {
		return nil, fmt.Errorf("WAV 文件太小")
	}
	
	reader := bytes.NewReader(data)
	
	// 跳过 RIFF header
	reader.Seek(22, io.SeekStart)
	
	var channels uint16
	binary.Read(reader, binary.LittleEndian, &channels)
	
	var sampleRate uint32
	binary.Read(reader, binary.LittleEndian, &sampleRate)
	
	// 跳过 ByteRate 和 BlockAlign
	reader.Seek(34, io.SeekStart)
	
	var bitsPerSample uint16
	binary.Read(reader, binary.LittleEndian, &bitsPerSample)
	
	// 查找 data chunk
	reader.Seek(36, io.SeekStart)
	
	return &WAVData{
		SampleRate:    int(sampleRate),
		Channels:      int(channels),
		BitsPerSample: int(bitsPerSample),
		AudioData:     data[44:],
	}, nil
}

// resampleWAV 重采样 WAV 数据（简单线性插值）
func resampleWAV(wavData *WAVData, targetSampleRate int) ([]byte, error) {
	if wavData.SampleRate == targetSampleRate {
		return ConvertToWAV(wavData.AudioData, wavData.SampleRate, wavData.Channels, wavData.BitsPerSample)
	}
	
	// 简单的线性插值重采样
	ratio := float64(targetSampleRate) / float64(wavData.SampleRate)
	bytesPerSample := wavData.BitsPerSample / 8
	samplesIn := len(wavData.AudioData) / bytesPerSample
	samplesOut := int(float64(samplesIn) * ratio)
	
	resampledData := make([]byte, samplesOut*bytesPerSample)
	
	for i := 0; i < samplesOut; i++ {
		srcPos := float64(i) / ratio
		srcIdx := int(srcPos)
		
		if srcIdx >= samplesIn-1 {
			srcIdx = samplesIn - 1
		}
		
		// 简单复制（更好的实现应该使用插值）
		for j := 0; j < bytesPerSample; j++ {
			resampledData[i*bytesPerSample+j] = wavData.AudioData[srcIdx*bytesPerSample+j]
		}
	}
	
	return ConvertToWAV(resampledData, targetSampleRate, wavData.Channels, wavData.BitsPerSample)
}
