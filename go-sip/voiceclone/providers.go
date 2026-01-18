package voiceclone

import (
	"fmt"
	"go-sip/voiceclone/volcengine"
	"log"
	"time"
)

// ProviderFactory 提供商工厂函数
type ProviderFactory func(config *Config) (Provider, error)

var providers = make(map[string]ProviderFactory)

// RegisterProvider 注册提供商
func RegisterProvider(name string, factory ProviderFactory) {
	providers[name] = factory
	log.Printf("✓ 注册音色克隆提供商: %s", name)
}

// CreateProvider 创建提供商实例
func CreateProvider(config *Config) (Provider, error) {
	factory, ok := providers[config.Provider]
	if !ok {
		return nil, fmt.Errorf("未知的音色克隆提供商: %s", config.Provider)
	}
	
	return factory(config)
}

// GetAvailableProviders 获取可用的提供商列表
func GetAvailableProviders() []string {
	var names []string
	for name := range providers {
		names = append(names, name)
	}
	return names
}

// init 自动注册所有提供商
func init() {
	// 火山引擎
	RegisterProvider("volcengine", func(config *Config) (Provider, error) {
		resourceID := config.ResourceID
		if resourceID == "" {
			resourceID = "seed-icl-2.0"
		}
		
		modelType := config.ModelType
		if modelType == 0 {
			modelType = 4
		}
		
		provider := volcengine.NewVolcengineProvider(config.AppID, config.Token, resourceID, modelType)
		return &volcengineAdapter{provider: provider}, nil
	})
	
	// 可以在这里添加更多提供商
	// RegisterProvider("aliyun", aliyun.NewAliyunProvider)
	// RegisterProvider("tencent", tencent.NewTencentProvider)
	// RegisterProvider("azure", azure.NewAzureProvider)
}

// volcengineAdapter 火山引擎适配器
type volcengineAdapter struct {
	provider *volcengine.VolcengineProvider
}

func (a *volcengineAdapter) Name() string {
	return a.provider.Name()
}

func (a *volcengineAdapter) UploadAudio(speakerID string, audioData []byte, language int, options map[string]interface{}) (*UploadResult, error) {
	result, err := a.provider.UploadAudio(speakerID, audioData, language, options)
	if err != nil {
		return nil, err
	}
	return &UploadResult{
		SpeakerID: result.SpeakerID,
		Status:    result.Status,
		Message:   result.Message,
	}, nil
}

func (a *volcengineAdapter) QueryStatus(speakerID string) (*StatusResult, error) {
	result, err := a.provider.QueryStatus(speakerID)
	if err != nil {
		return nil, err
	}
	return &StatusResult{
		SpeakerID:  result.SpeakerID,
		Status:     result.Status,
		StatusText: result.StatusText,
		CreateTime: result.CreateTime,
		Version:    result.Version,
		DemoAudio:  result.DemoAudio,
	}, nil
}

func (a *volcengineAdapter) WaitForTraining(speakerID string, maxWaitTime time.Duration) (*StatusResult, error) {
	result, err := a.provider.WaitForTraining(speakerID, maxWaitTime)
	if err != nil {
		return nil, err
	}
	return &StatusResult{
		SpeakerID:  result.SpeakerID,
		Status:     result.Status,
		StatusText: result.StatusText,
		CreateTime: result.CreateTime,
		Version:    result.Version,
		DemoAudio:  result.DemoAudio,
	}, nil
}

func (a *volcengineAdapter) IsReady(speakerID string) (bool, error) {
	return a.provider.IsReady(speakerID)
}

func (a *volcengineAdapter) Close() error {
	return a.provider.Close()
}
