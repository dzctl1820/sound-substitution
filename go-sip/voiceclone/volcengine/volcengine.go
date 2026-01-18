package volcengine

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	BaseURL = "https://openspeech.bytedance.com"
	
	// Resource IDs
	ResourceICL10 = "seed-icl-1.0"
	ResourceICL20 = "seed-icl-2.0"
	
	// Model Types
	ModelTypeMEGA       = 0
	ModelTypeICL10      = 1
	ModelTypeDiTStd     = 2
	ModelTypeDiTRestore = 3
	ModelTypeICL20      = 4
)

// Provider 火山引擎音色克隆提供商
type Provider struct {
	appID      string
	token      string
	resourceID string
	modelType  int
	httpClient *http.Client
}

// NewProvider 创建火山引擎提供商
func NewProvider(appID, token, resourceID string, modelType int) *Provider {
	return &Provider{
		appID:      appID,
		token:      token,
		resourceID: resourceID,
		modelType:  modelType,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Name 返回提供商名称
func (p *Provider) Name() string {
	return "volcengine"
}

// UploadAudioRequest 上传音频请求
type UploadAudioRequest struct {
	AppID       string        `json:"appid"`
	SpeakerID   string        `json:"speaker_id"`
	Audios      []AudioData   `json:"audios"`
	Source      int           `json:"source"`
	Language    int           `json:"language"`
	ModelType   int           `json:"model_type"`
	ExtraParams string        `json:"extra_params,omitempty"`
}

// AudioData 音频数据
type AudioData struct {
	AudioBytes  string `json:"audio_bytes"`
	AudioFormat string `json:"audio_format,omitempty"`
	Text        string `json:"text,omitempty"`
}

// UploadAudioResponse 上传音频响应
type UploadAudioResponse struct {
	BaseResp struct {
		StatusCode    int    `json:"StatusCode"`
		StatusMessage string `json:"StatusMessage"`
	} `json:"BaseResp"`
	SpeakerID string `json:"speaker_id"`
}

// StatusQueryRequest 状态查询请求
type StatusQueryRequest struct {
	AppID     string `json:"appid"`
	SpeakerID string `json:"speaker_id"`
}

// StatusResponse 状态查询响应
type StatusResponse struct {
	BaseResp struct {
		StatusCode    int    `json:"StatusCode"`
		StatusMessage string `json:"StatusMessage"`
	} `json:"BaseResp"`
	SpeakerID  string `json:"speaker_id"`
	Status     int    `json:"status"`
	CreateTime int64  `json:"create_time"`
	Version    string `json:"version"`
	DemoAudio  string `json:"demo_audio,omitempty"`
}

// UploadAudio 上传音频训练音色
func (p *Provider) UploadAudio(speakerID string, audioData []byte, language int, options map[string]interface{}) error {
	// Base64编码
	audioBase64 := base64.StdEncoding.EncodeToString(audioData)
	
	// 构建请求
	req := UploadAudioRequest{
		AppID:     p.appID,
		SpeakerID: speakerID,
		Audios: []AudioData{
			{
				AudioBytes:  audioBase64,
				AudioFormat: "wav",
			},
		},
		Source:    2,
		Language:  language,
		ModelType: p.modelType,
	}
	
	reqBody, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("序列化请求失败: %w", err)
	}
	
	// 发送请求
	httpReq, err := http.NewRequest("POST", BaseURL+"/api/v1/mega_tts/audio/upload", bytes.NewBuffer(reqBody))
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer;"+p.token)
	httpReq.Header.Set("Resource-Id", p.resourceID)
	
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}
	
	var result UploadAudioResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("解析响应失败: %w, body: %s", err, string(body))
	}
	
	if result.BaseResp.StatusCode != 0 {
		return fmt.Errorf("上传失败 (code=%d): %s", result.BaseResp.StatusCode, result.BaseResp.StatusMessage)
	}
	
	return nil
}

// QueryStatus 查询训练状态
func (p *Provider) QueryStatus(speakerID string) (*StatusResponse, error) {
	req := StatusQueryRequest{
		AppID:     p.appID,
		SpeakerID: speakerID,
	}
	
	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %w", err)
	}
	
	httpReq, err := http.NewRequest("POST", BaseURL+"/api/v1/mega_tts/status", bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer;"+p.token)
	httpReq.Header.Set("Resource-Id", p.resourceID)
	
	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	
	var result StatusResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}
	
	if result.BaseResp.StatusCode != 0 {
		return nil, fmt.Errorf("查询失败 (code=%d): %s", result.BaseResp.StatusCode, result.BaseResp.StatusMessage)
	}
	
	return &result, nil
}

// WaitForTraining 等待训练完成
func (p *Provider) WaitForTraining(speakerID string, maxWaitTime time.Duration) (*StatusResponse, error) {
	startTime := time.Now()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			status, err := p.QueryStatus(speakerID)
			if err != nil {
				return nil, err
			}
			
			switch status.Status {
			case 2, 4: // Success or Active
				return status, nil
			case 3: // Failed
				return nil, fmt.Errorf("训练失败")
			case 1: // Training
				// 继续等待
			}
			
			if maxWaitTime > 0 && time.Since(startTime) > maxWaitTime {
				return nil, fmt.Errorf("等待超时")
			}
		}
	}
}

// IsReady 检查音色是否可用
func (p *Provider) IsReady(speakerID string) (bool, error) {
	status, err := p.QueryStatus(speakerID)
	if err != nil {
		return false, err
	}
	
	return status.Status == 2 || status.Status == 4, nil
}

// Close 关闭连接
func (p *Provider) Close() error {
	return nil
}
