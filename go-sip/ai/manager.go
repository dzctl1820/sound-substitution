package ai

import (
	"context"
	"fmt"
	"log"
	"sync"
)

// Manager AI 管理器
type Manager struct {
	factory  *Factory
	provider AIProvider
	mu       sync.RWMutex
}

// NewManager 创建新的 AI 管理器
func NewManager() *Manager {
	return &Manager{
		factory: NewFactory(),
	}
}

// Initialize 初始化 AI 提供商
func (m *Manager) Initialize(config *Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	// 关闭旧的提供商
	if m.provider != nil {
		m.provider.Close()
	}
	
	// 创建新的提供商
	provider, err := m.factory.Create(config)
	if err != nil {
		return fmt.Errorf("创建 AI 提供商失败: %w", err)
	}
	
	m.provider = provider
	log.Printf("✓ AI 提供商已初始化: %s", provider.GetName())
	return nil
}

// Chat 发送聊天消息
func (m *Manager) Chat(ctx context.Context, message string) (string, error) {
	m.mu.RLock()
	provider := m.provider
	m.mu.RUnlock()
	
	if provider == nil {
		return "", fmt.Errorf("AI 提供商未初始化")
	}
	
	return provider.Chat(ctx, message)
}

// ChatStream 发送流式聊天消息
func (m *Manager) ChatStream(ctx context.Context, message string) (<-chan string, <-chan error) {
	m.mu.RLock()
	provider := m.provider
	m.mu.RUnlock()
	
	if provider == nil {
		errChan := make(chan error, 1)
		errChan <- fmt.Errorf("AI 提供商未初始化")
		close(errChan)
		return nil, errChan
	}
	
	return provider.ChatStream(ctx, message)
}

// SpeechToText 语音转文字
func (m *Manager) SpeechToText(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	m.mu.RLock()
	provider := m.provider
	m.mu.RUnlock()
	
	if provider == nil {
		return "", fmt.Errorf("AI 提供商未初始化")
	}
	
	return provider.SpeechToText(ctx, audioData, format)
}

// TextToSpeech 文字转语音
func (m *Manager) TextToSpeech(ctx context.Context, text string) ([]byte, error) {
	m.mu.RLock()
	provider := m.provider
	m.mu.RUnlock()
	
	if provider == nil {
		return nil, fmt.Errorf("AI 提供商未初始化")
	}
	
	return provider.TextToSpeech(ctx, text)
}

// IsInitialized 检查是否已初始化
func (m *Manager) IsInitialized() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.provider != nil
}

// GetProviderName 获取当前提供商名称
func (m *Manager) GetProviderName() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	if m.provider == nil {
		return "未初始化"
	}
	return m.provider.GetName()
}

// RegisterProvider 注册提供商
func (m *Manager) RegisterProvider(name string, constructor func(*Config) (AIProvider, error)) {
	m.factory.Register(name, constructor)
}

// Close 关闭管理器
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	if m.provider != nil {
		err := m.provider.Close()
		m.provider = nil
		return err
	}
	return nil
}
