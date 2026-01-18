package speech

import (
	"context"
	"io"
)

// AudioFormat 音频格式
type AudioFormat struct {
	SampleRate int    // 采样率 (如 8000, 16000)
	Channels   int    // 声道数 (1=单声道, 2=立体声)
	BitDepth   int    // 位深度 (如 8, 16)
	Encoding   string // 编码格式 (如 "pcm", "opus", "mp3")
}

// ASRProvider 语音识别提供商接口
type ASRProvider interface {
	// GetName 返回提供商名称
	GetName() string
	
	// RecognizeStream 实时流式语音识别
	// 返回识别结果通道和错误通道
	RecognizeStream(ctx context.Context, audioStream <-chan []byte, format AudioFormat) (<-chan RecognitionResult, <-chan error)
	
	// RecognizeFile 识别完整音频文件
	Recognize(ctx context.Context, audioData []byte, format AudioFormat) (string, error)
	
	// Close 关闭连接并清理资源
	Close() error
}

// TTSProvider 语音合成提供商接口
type TTSProvider interface {
	// GetName 返回提供商名称
	GetName() string
	
	// SynthesizeStream 流式语音合成
	// 返回音频数据流通道和错误通道
	SynthesizeStream(ctx context.Context, text string) (<-chan []byte, <-chan error, AudioFormat)
	
	// Synthesize 合成完整音频
	Synthesize(ctx context.Context, text string) ([]byte, AudioFormat, error)
	
	// Close 关闭连接并清理资源
	Close() error
}

// RecognitionResult 识别结果
type RecognitionResult struct {
	Text      string  // 识别的文本
	IsFinal   bool    // 是否是最终结果
	Confidence float64 // 置信度 (0-1)
}

// Config 语音服务配置
type Config struct {
	// 提供商名称 (tencent, aliyun, baidu, xfyun, azure)
	Provider string
	
	// 认证信息
	AppID     string
	SecretID  string
	SecretKey string
	APIKey    string
	
	// ASR 配置
	ASRModel    string // 识别模型
	ASRLanguage string // 识别语言 (zh, en, etc.)
	
	// TTS 配置
	TTSModel    string // 合成模型
	TTSVoice    string // 音色
	TTSSpeed    int    // 语速 (0-100)
	TTSVolume   int    // 音量 (0-100)
	
	// 其他选项
	Options map[string]string
}

// SpeechService 语音服务（同时支持 ASR 和 TTS）
type SpeechService interface {
	ASRProvider
	TTSProvider
}

// StreamWriter 音频流写入器接口
type StreamWriter interface {
	io.Writer
	Close() error
}

