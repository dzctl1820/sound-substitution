package voiceclone

import "time"

// Provider 音色克隆提供商接口
type Provider interface {
	// Name 返回提供商名称
	Name() string
	
	// UploadAudio 上传音频训练音色
	UploadAudio(speakerID string, audioData []byte, language int, options map[string]interface{}) (*UploadResult, error)
	
	// QueryStatus 查询训练状态
	QueryStatus(speakerID string) (*StatusResult, error)
	
	// WaitForTraining 等待训练完成
	WaitForTraining(speakerID string, maxWaitTime time.Duration) (*StatusResult, error)
	
	// IsReady 检查音色是否可用
	IsReady(speakerID string) (bool, error)
	
	// Close 关闭连接
	Close() error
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
	Status     int    // 0=未训练, 1=训练中, 2=成功, 3=失败, 4=已激活
	StatusText string
	CreateTime int64
	Version    string
	DemoAudio  string
}

// Config 音色克隆配置
type Config struct {
	Provider string // volcengine, aliyun, tencent, azure, etc.
	
	// 通用配置
	AppID     string
	APIKey    string
	SecretKey string
	Token     string
	
	// 特定配置
	ResourceID string // 火山引擎: seed-icl-1.0, seed-icl-2.0
	ModelType  int    // 火山引擎: 1=ICL1.0, 4=ICL2.0
	
	// 其他选项
	Options map[string]string
}

// 状态常量
const (
	StatusNotFound = 0
	StatusTraining = 1
	StatusSuccess  = 2
	StatusFailed   = 3
	StatusActive   = 4
)

// 语言常量
const (
	LangChinese    = 0
	LangEnglish    = 1
	LangJapanese   = 2
	LangSpanish    = 3
	LangIndonesian = 4
	LangPortuguese = 5
)

// GetStatusString 获取状态字符串
func GetStatusString(status int) string {
	switch status {
	case StatusNotFound:
		return "未训练"
	case StatusTraining:
		return "训练中"
	case StatusSuccess:
		return "训练成功"
	case StatusFailed:
		return "训练失败"
	case StatusActive:
		return "已激活"
	default:
		return "未知状态"
	}
}
