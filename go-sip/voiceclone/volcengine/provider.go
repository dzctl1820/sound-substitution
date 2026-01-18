package volcengine

import (
	"time"
)

// VolcengineProvider 火山引擎提供商适配器
type VolcengineProvider struct {
	client *Provider
}

// UploadResult 上传结果
type UploadResult struct {
	SpeakerID string
	Status    string
	Message   string
}

// StatusResult 状态查询结果
type StatusResult struct {
	SpeakerID  string
	Status     int
	StatusText string
	CreateTime int64
	Version    string
	DemoAudio  string
}

// NewVolcengineProvider 创建火山引擎提供商
func NewVolcengineProvider(appID, token, resourceID string, modelType int) *VolcengineProvider {
	client := NewProvider(appID, token, resourceID, modelType)
	
	return &VolcengineProvider{
		client: client,
	}
}

// Name 返回提供商名称
func (p *VolcengineProvider) Name() string {
	return "volcengine"
}

// UploadAudio 上传音频训练音色
func (p *VolcengineProvider) UploadAudio(speakerID string, audioData []byte, language int, options map[string]interface{}) (*UploadResult, error) {
	err := p.client.UploadAudio(speakerID, audioData, language, options)
	if err != nil {
		return nil, err
	}
	
	return &UploadResult{
		SpeakerID: speakerID,
		Status:    "training",
		Message:   "音频上传成功，训练已开始",
	}, nil
}

// QueryStatus 查询训练状态
func (p *VolcengineProvider) QueryStatus(speakerID string) (*StatusResult, error) {
	status, err := p.client.QueryStatus(speakerID)
	if err != nil {
		return nil, err
	}
	
	return &StatusResult{
		SpeakerID:  status.SpeakerID,
		Status:     status.Status,
		StatusText: getStatusString(status.Status),
		CreateTime: status.CreateTime,
		Version:    status.Version,
		DemoAudio:  status.DemoAudio,
	}, nil
}

// WaitForTraining 等待训练完成
func (p *VolcengineProvider) WaitForTraining(speakerID string, maxWaitTime time.Duration) (*StatusResult, error) {
	status, err := p.client.WaitForTraining(speakerID, maxWaitTime)
	if err != nil {
		return nil, err
	}
	
	return &StatusResult{
		SpeakerID:  status.SpeakerID,
		Status:     status.Status,
		StatusText: getStatusString(status.Status),
		CreateTime: status.CreateTime,
		Version:    status.Version,
		DemoAudio:  status.DemoAudio,
	}, nil
}

// IsReady 检查音色是否可用
func (p *VolcengineProvider) IsReady(speakerID string) (bool, error) {
	return p.client.IsReady(speakerID)
}

// Close 关闭连接
func (p *VolcengineProvider) Close() error {
	return p.client.Close()
}

func getStatusString(status int) string {
	switch status {
	case 0:
		return "未训练"
	case 1:
		return "训练中"
	case 2:
		return "训练成功"
	case 3:
		return "训练失败"
	case 4:
		return "已激活"
	default:
		return "未知状态"
	}
}
