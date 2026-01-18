package ai

import (
	"context"
	
	"go-sip/ai/qwen"
)

// RegisterAllProviders 注册所有 AI 提供商
func RegisterAllProviders(manager *Manager) {
	// 注册阿里云千问
	manager.RegisterProvider("qwen", func(config *Config) (AIProvider, error) {
		qwenConfig := &qwen.Config{
			Provider:  config.Provider,
			APIKey:    config.APIKey,
			APISecret: config.APISecret,
			Model:     config.Model,
			BaseURL:   config.BaseURL,
			Options:   config.Options,
		}
		provider, err := qwen.NewQwenProvider(qwenConfig)
		if err != nil {
			return nil, err
		}
		return &qwenAdapter{provider: provider}, nil
	})
	
	// 未来可以在这里注册更多提供商
	// manager.RegisterProvider("openai", openai.NewOpenAIProvider)
	// manager.RegisterProvider("claude", claude.NewClaudeProvider)
	// manager.RegisterProvider("gemini", gemini.NewGeminiProvider)
}

// qwenAdapter 适配器，将 qwen.QwenProvider 适配为 AIProvider 接口
type qwenAdapter struct {
	provider *qwen.QwenProvider
}

func (a *qwenAdapter) GetName() string {
	return a.provider.GetName()
}

func (a *qwenAdapter) Chat(ctx context.Context, message string) (string, error) {
	return a.provider.Chat(ctx, message)
}

func (a *qwenAdapter) ChatStream(ctx context.Context, message string) (<-chan string, <-chan error) {
	return a.provider.ChatStream(ctx, message)
}

func (a *qwenAdapter) SpeechToText(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	qwenFormat := qwen.AudioFormat{
		SampleRate: format.SampleRate,
		Channels:   format.Channels,
		BitDepth:   format.BitDepth,
		Encoding:   format.Encoding,
	}
	return a.provider.SpeechToText(ctx, audioData, qwenFormat)
}

func (a *qwenAdapter) TextToSpeech(ctx context.Context, text string) ([]byte, error) {
	return a.provider.TextToSpeech(ctx, text)
}

func (a *qwenAdapter) Close() error {
	return a.provider.Close()
}
