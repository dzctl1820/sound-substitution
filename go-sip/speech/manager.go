package speech

import (
	"context"
	"fmt"
	"log"
	"sync"
)

// Manager 语音服务管理器
type Manager struct {
	asrFactory *ASRFactory
	ttsFactory *TTSFactory
	asrProvider ASRProvider
	ttsProvider TTSProvider
	mu         sync.RWMutex
}

// NewManager 创建新的语音服务管理器
func NewManager() *Manager {
	return &Manager{
		asrFactory: NewASRFactory(),
		ttsFactory: NewTTSFactory(),
	}
}

// InitializeASR 初始化 ASR 提供商
func (m *Manager) InitializeASR(config *Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	// 关闭旧的提供商
	if m.asrProvider != nil {
		m.asrProvider.Close()
	}
	
	// 创建新的提供商
	provider, err := m.asrFactory.Create(config)
	if err != nil {
		return fmt.Errorf("创建 ASR 提供商失败: %w", err)
	}
	
	m.asrProvider = provider
	log.Printf("✓ ASR 提供商已初始化: %s", provider.GetName())
	return nil
}

// InitializeTTS 初始化 TTS 提供商
func (m *Manager) InitializeTTS(config *Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	// 关闭旧的提供商
	if m.ttsProvider != nil {
		m.ttsProvider.Close()
	}
	
	// 创建新的提供商
	provider, err := m.ttsFactory.Create(config)
	if err != nil {
		return fmt.Errorf("创建 TTS 提供商失败: %w", err)
	}
	
	m.ttsProvider = provider
	log.Printf("✓ TTS 提供商已初始化: %s", provider.GetName())
	return nil
}

// RecognizeStream 实时流式语音识别
func (m *Manager) RecognizeStream(ctx context.Context, audioStream <-chan []byte, format AudioFormat) (<-chan RecognitionResult, <-chan error) {
	m.mu.RLock()
	provider := m.asrProvider
	m.mu.RUnlock()
	
	if provider == nil {
		errChan := make(chan error, 1)
		errChan <- fmt.Errorf("ASR 提供商未初始化")
		close(errChan)
		return nil, errChan
	}
	
	return provider.RecognizeStream(ctx, audioStream, format)
}

// Recognize 识别完整音频
func (m *Manager) Recognize(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	m.mu.RLock()
	provider := m.asrProvider
	m.mu.RUnlock()
	
	if provider == nil {
		return "", fmt.Errorf("ASR 提供商未初始化")
	}
	
	return provider.Recognize(ctx, audioData, format)
}

// SynthesizeStream 流式语音合成
func (m *Manager) SynthesizeStream(ctx context.Context, text string) (<-chan []byte, <-chan error, AudioFormat) {
	m.mu.RLock()
	provider := m.ttsProvider
	m.mu.RUnlock()
	
	if provider == nil {
		errChan := make(chan error, 1)
		errChan <- fmt.Errorf("TTS 提供商未初始化")
		close(errChan)
		return nil, errChan, AudioFormat{}
	}
	
	return provider.SynthesizeStream(ctx, text)
}

// Synthesize 合成完整音频
func (m *Manager) Synthesize(ctx context.Context, text string) ([]byte, AudioFormat, error) {
	m.mu.RLock()
	provider := m.ttsProvider
	m.mu.RUnlock()
	
	if provider == nil {
		return nil, AudioFormat{}, fmt.Errorf("TTS 提供商未初始化")
	}
	
	return provider.Synthesize(ctx, text)
}

// IsASRInitialized 检查 ASR 是否已初始化
func (m *Manager) IsASRInitialized() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.asrProvider != nil
}

// IsTTSInitialized 检查 TTS 是否已初始化
func (m *Manager) IsTTSInitialized() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.ttsProvider != nil
}

// GetASRProviderName 获取当前 ASR 提供商名称
func (m *Manager) GetASRProviderName() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	if m.asrProvider == nil {
		return "未初始化"
	}
	return m.asrProvider.GetName()
}

// GetTTSProviderName 获取当前 TTS 提供商名称
func (m *Manager) GetTTSProviderName() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	if m.ttsProvider == nil {
		return "未初始化"
	}
	return m.ttsProvider.GetName()
}

// RegisterASRProvider 注册 ASR 提供商
func (m *Manager) RegisterASRProvider(name string, constructor func(*Config) (ASRProvider, error)) {
	m.asrFactory.Register(name, constructor)
}

// RegisterTTSProvider 注册 TTS 提供商
func (m *Manager) RegisterTTSProvider(name string, constructor func(*Config) (TTSProvider, error)) {
	m.ttsFactory.Register(name, constructor)
}

// Close 关闭管理器
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	var err error
	if m.asrProvider != nil {
		if e := m.asrProvider.Close(); e != nil {
			err = e
		}
		m.asrProvider = nil
	}
	
	if m.ttsProvider != nil {
		if e := m.ttsProvider.Close(); e != nil {
			err = e
		}
		m.ttsProvider = nil
	}
	
	return err
}

