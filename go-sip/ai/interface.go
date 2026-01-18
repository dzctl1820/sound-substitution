package ai

import (
	"context"
	"io"
)

// AIProvider 定义 AI 服务提供商接口
type AIProvider interface {
	// GetName 返回提供商名称
	GetName() string
	
	// Chat 发送文本消息并获取响应
	Chat(ctx context.Context, message string) (string, error)
	
	// ChatStream 发送文本消息并获取流式响应
	ChatStream(ctx context.Context, message string) (<-chan string, <-chan error)
	
	// SpeechToText 语音转文字
	SpeechToText(ctx context.Context, audioData []byte, format AudioFormat) (string, error)
	
	// TextToSpeech 文字转语音
	TextToSpeech(ctx context.Context, text string) ([]byte, error)
	
	// Close 关闭连接并清理资源
	Close() error
}

// AudioFormat 音频格式
type AudioFormat struct {
	SampleRate int    // 采样率
	Channels   int    // 声道数
	BitDepth   int    // 位深度
	Encoding   string // 编码格式 (pcm, wav, mp3, etc.)
}

// ChatMessage 聊天消息
type ChatMessage struct {
	Role    string // system, user, assistant
	Content string
}

// ChatOptions 聊天选项
type ChatOptions struct {
	Temperature float32  // 温度参数 (0-1)
	MaxTokens   int      // 最大 token 数
	TopP        float32  // Top-P 采样
	History     []ChatMessage // 历史消息
}

// Config AI 配置
type Config struct {
	Provider    string            // 提供商名称 (qwen, openai, etc.)
	APIKey      string            // API 密钥
	APISecret   string            // API 密钥（某些服务需要）
	Model       string            // 模型名称
	BaseURL     string            // API 基础 URL（可选）
	Options     map[string]string // 其他选项
}

// Factory AI 提供商工厂
type Factory struct {
	providers map[string]func(*Config) (AIProvider, error)
}

// NewFactory 创建新的工厂
func NewFactory() *Factory {
	return &Factory{
		providers: make(map[string]func(*Config) (AIProvider, error)),
	}
}

// Register 注册提供商
func (f *Factory) Register(name string, constructor func(*Config) (AIProvider, error)) {
	f.providers[name] = constructor
}

// Create 创建 AI 提供商实例
func (f *Factory) Create(config *Config) (AIProvider, error) {
	constructor, exists := f.providers[config.Provider]
	if !exists {
		return nil, &ProviderNotFoundError{Provider: config.Provider}
	}
	return constructor(config)
}

// ProviderNotFoundError 提供商未找到错误
type ProviderNotFoundError struct {
	Provider string
}

func (e *ProviderNotFoundError) Error() string {
	return "AI provider not found: " + e.Provider
}

// StreamReader 流式读取器接口
type StreamReader interface {
	io.Reader
	io.Closer
}
