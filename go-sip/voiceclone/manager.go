package voiceclone

import (
	"fmt"
	"log"
	"time"
)

// Manager 音色克隆管理器
type Manager struct {
	provider Provider
	config   *Config
}

// NewManager 创建音色克隆管理器
func NewManager(config *Config) (*Manager, error) {
	provider, err := CreateProvider(config)
	if err != nil {
		return nil, fmt.Errorf("创建提供商失败: %w", err)
	}
	
	return &Manager{
		provider: provider,
		config:   config,
	}, nil
}

// UploadAndTrain 上传音频并训练音色
func (m *Manager) UploadAndTrain(speakerID string, audioData []byte, language int) (*UploadResult, error) {
	log.Printf("🎤 开始上传音频训练音色: %s (提供商: %s)", speakerID, m.provider.Name())
	
	result, err := m.provider.UploadAudio(speakerID, audioData, language, nil)
	if err != nil {
		return nil, fmt.Errorf("上传音频失败: %w", err)
	}
	
	log.Printf("✓ 音频上传成功，SpeakerID: %s", result.SpeakerID)
	return result, nil
}

// CheckStatus 检查训练状态
func (m *Manager) CheckStatus(speakerID string) (*StatusResult, error) {
	return m.provider.QueryStatus(speakerID)
}

// WaitForCompletion 等待训练完成
func (m *Manager) WaitForCompletion(speakerID string) (*StatusResult, error) {
	log.Printf("⏳ 等待训练完成: %s", speakerID)
	
	status, err := m.provider.WaitForTraining(speakerID, 0) // 无超时限制
	if err != nil {
		return nil, fmt.Errorf("等待训练失败: %w", err)
	}
	
	log.Printf("✓ 训练完成！状态: %s", status.StatusText)
	if status.DemoAudio != "" {
		log.Printf("  试听链接: %s", status.DemoAudio)
	}
	
	return status, nil
}

// WaitForCompletionWithTimeout 等待训练完成（带超时）
func (m *Manager) WaitForCompletionWithTimeout(speakerID string, timeout time.Duration) (*StatusResult, error) {
	log.Printf("⏳ 等待训练完成: %s (超时: %v)", speakerID, timeout)
	
	status, err := m.provider.WaitForTraining(speakerID, timeout)
	if err != nil {
		return nil, fmt.Errorf("等待训练失败: %w", err)
	}
	
	log.Printf("✓ 训练完成！状态: %s", status.StatusText)
	if status.DemoAudio != "" {
		log.Printf("  试听链接: %s", status.DemoAudio)
	}
	
	return status, nil
}

// IsReady 检查音色是否可用
func (m *Manager) IsReady(speakerID string) (bool, error) {
	return m.provider.IsReady(speakerID)
}

// GetProvider 获取提供商
func (m *Manager) GetProvider() Provider {
	return m.provider
}

// GetProviderName 获取提供商名称
func (m *Manager) GetProviderName() string {
	return m.provider.Name()
}

// Close 关闭管理器
func (m *Manager) Close() error {
	if m.provider != nil {
		return m.provider.Close()
	}
	return nil
}
