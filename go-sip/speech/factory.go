package speech

import (
	"fmt"
	"sync"
)

// ASRFactory ASR 提供商工厂
type ASRFactory struct {
	constructors map[string]func(*Config) (ASRProvider, error)
	mu           sync.RWMutex
}

// NewASRFactory 创建新的 ASR 工厂
func NewASRFactory() *ASRFactory {
	return &ASRFactory{
		constructors: make(map[string]func(*Config) (ASRProvider, error)),
	}
}

// Register 注册 ASR 提供商构造函数
func (f *ASRFactory) Register(name string, constructor func(*Config) (ASRProvider, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.constructors[name] = constructor
}

// Create 创建 ASR 提供商实例
func (f *ASRFactory) Create(config *Config) (ASRProvider, error) {
	f.mu.RLock()
	constructor, exists := f.constructors[config.Provider]
	f.mu.RUnlock()
	
	if !exists {
		return nil, fmt.Errorf("未知的 ASR 提供商: %s", config.Provider)
	}
	
	return constructor(config)
}

// TTSFactory TTS 提供商工厂
type TTSFactory struct {
	constructors map[string]func(*Config) (TTSProvider, error)
	mu           sync.RWMutex
}

// NewTTSFactory 创建新的 TTS 工厂
func NewTTSFactory() *TTSFactory {
	return &TTSFactory{
		constructors: make(map[string]func(*Config) (TTSProvider, error)),
	}
}

// Register 注册 TTS 提供商构造函数
func (f *TTSFactory) Register(name string, constructor func(*Config) (TTSProvider, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.constructors[name] = constructor
}

// Create 创建 TTS 提供商实例
func (f *TTSFactory) Create(config *Config) (TTSProvider, error) {
	f.mu.RLock()
	constructor, exists := f.constructors[config.Provider]
	f.mu.RUnlock()
	
	if !exists {
		return nil, fmt.Errorf("未知的 TTS 提供商: %s", config.Provider)
	}
	
	return constructor(config)
}

