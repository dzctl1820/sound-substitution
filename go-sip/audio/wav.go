package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

// WAVHeader 表示 WAV 文件头
type WAVHeader struct {
	ChunkID       [4]byte
	ChunkSize     uint32
	Format        [4]byte
	Subchunk1ID   [4]byte
	Subchunk1Size uint32
	AudioFormat   uint16
	NumChannels   uint16
	SampleRate    uint32
	ByteRate      uint32
	BlockAlign    uint16
	BitsPerSample uint16
	Subchunk2ID   [4]byte
	Subchunk2Size uint32
}

// WAVReader 读取和解析 WAV 文件
type WAVReader struct {
	file       *os.File
	header     *WAVHeader
	dataStart  int64
	dataSize   int64
	sampleRate int
	channels   int
	bitDepth   int
}

// NewWAVReader 创建新的 WAV 读取器
func NewWAVReader(filename string) (*WAVReader, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open WAV file: %w", err)
	}

	reader := &WAVReader{
		file: file,
	}

	// 读取头部
	header := &WAVHeader{}
	err = binary.Read(file, binary.LittleEndian, header)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to read WAV header: %w", err)
	}

	// 验证 WAV 格式
	if string(header.ChunkID[:]) != "RIFF" || string(header.Format[:]) != "WAVE" {
		file.Close()
		return nil, errors.New("invalid WAV file format")
	}

	if header.AudioFormat != 1 { // PCM = 1
		file.Close()
		return nil, fmt.Errorf("unsupported audio format: %d (only PCM supported)", header.AudioFormat)
	}

	reader.header = header
	reader.sampleRate = int(header.SampleRate)
	reader.channels = int(header.NumChannels)
	reader.bitDepth = int(header.BitsPerSample)

	// 查找数据块（跳过任何额外的块，如 LIST、INFO 等）
	currentPos := int64(12 + 8 + int(header.Subchunk1Size))
	_, err = file.Seek(currentPos, 0)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to seek to first chunk: %w", err)
	}

	// 搜索数据块
	var chunkID [4]byte
	var chunkSize uint32
	maxAttempts := 20 // 防止无限循环
	
	for i := 0; i < maxAttempts; i++ {
		err = binary.Read(file, binary.LittleEndian, &chunkID)
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("failed to read chunk ID: %w", err)
		}
		
		err = binary.Read(file, binary.LittleEndian, &chunkSize)
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("failed to read chunk size: %w", err)
		}
		
		if string(chunkID[:]) == "data" {
			// 找到数据块
			reader.dataStart, err = file.Seek(0, 1) // 当前位置是数据开始位置
			if err != nil {
				file.Close()
				return nil, fmt.Errorf("failed to get data position: %w", err)
			}
			reader.dataSize = int64(chunkSize)
			break
		}
		
		// 跳过此块并尝试下一个
		_, err = file.Seek(int64(chunkSize), 1)
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("failed to skip chunk: %w", err)
		}
	}
	
	if reader.dataStart == 0 {
		file.Close()
		return nil, errors.New("data chunk not found after searching")
	}

	return reader, nil
}

// GetSampleRate 返回采样率
func (r *WAVReader) GetSampleRate() int {
	return r.sampleRate
}

// GetChannels 返回声道数
func (r *WAVReader) GetChannels() int {
	return r.channels
}

// GetBitDepth 返回位深度
func (r *WAVReader) GetBitDepth() int {
	return r.bitDepth
}

// GetDataSize 返回 PCM 数据的字节大小
func (r *WAVReader) GetDataSize() int64 {
	return r.dataSize
}

// ReadPCM 将 PCM 数据读取到提供的缓冲区
// 返回读取的 PCM 样本数
func (r *WAVReader) ReadPCM(pcm []int16) (int, error) {
	bytesPerSample := r.bitDepth / 8
	bytesToRead := len(pcm) * bytesPerSample

	buffer := make([]byte, bytesToRead)
	n, err := r.file.Read(buffer)

	if err != nil {
		return 0, err
	}

	// 将字节转换为 int16
	if r.bitDepth == 16 {
		maxSamples := n / 2
		for i := 0; i < maxSamples; i++ {
			pcm[i] = int16(binary.LittleEndian.Uint16(buffer[i*2 : (i+1)*2]))
		}
	}

	return n / bytesPerSample, nil
}

// SeekToBeginning 定位到 PCM 数据的开头
func (r *WAVReader) SeekToBeginning() error {
	_, err := r.file.Seek(r.dataStart, 0)
	return err
}

// Close 关闭 WAV 文件
func (r *WAVReader) Close() error {
	if r.file != nil {
		return r.file.Close()
	}
	return nil
}
