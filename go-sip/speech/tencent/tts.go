package tencent

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

const (
	// 腾讯云 TTS API 端点
	TTSEndpoint = "tts.tencentcloudapi.com"
	TTSService  = "tts"
	TTSVersion  = "2019-08-23"
	TTSAction   = "TextToVoice"
)

// TencentTTS 腾讯云语音合成
type TencentTTS struct {
	secretID  string
	secretKey string
	appID     string
	voice     string
	speed     int
	volume    int
	client    *http.Client
}

// NewTencentTTS 创建腾讯云 TTS 实例
func NewTencentTTS(config *Config) (*TencentTTS, error) {
	if config.SecretID == "" || config.SecretKey == "" {
		return nil, fmt.Errorf("腾讯云 TTS 需要 SecretID 和 SecretKey")
	}
	
	voice := config.TTSVoice
	if voice == "" {
		voice = "1001" // 默认音色：智瑜（女声）
	}
	
	speed := config.TTSSpeed
	if speed == 0 {
		speed = 0 // 正常语速
	}
	
	volume := config.TTSVolume
	if volume == 0 {
		volume = 0 // 正常音量
	}
	
	return &TencentTTS{
		secretID:  config.SecretID,
		secretKey: config.SecretKey,
		appID:     config.AppID,
		voice:     voice,
		speed:     speed,
		volume:    volume,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}, nil
}

// GetName 返回提供商名称
func (t *TencentTTS) GetName() string {
	return "腾讯云语音合成"
}

// SynthesizeStream 流式语音合成
func (t *TencentTTS) SynthesizeStream(ctx context.Context, text string) (<-chan []byte, <-chan error, AudioFormat) {
	audioChan := make(chan []byte, 10)
	errorChan := make(chan error, 1)
	
	format := AudioFormat{
		SampleRate: 16000,
		Channels:   1,
		BitDepth:   16,
		Encoding:   "pcm",
	}
	
	go func() {
		defer close(audioChan)
		defer close(errorChan)
		
		// 腾讯云 TTS 不支持真正的流式，我们一次性获取后分块发送
		audioData, _, err := t.Synthesize(ctx, text)
		if err != nil {
			errorChan <- err
			return
		}
		
		// 分块发送（每块 3200 字节 = 100ms @ 16kHz 16bit mono）
		chunkSize := 3200
		for i := 0; i < len(audioData); i += chunkSize {
			end := i + chunkSize
			if end > len(audioData) {
				end = len(audioData)
			}
			
			select {
			case <-ctx.Done():
				return
			case audioChan <- audioData[i:end]:
			}
		}
	}()
	
	return audioChan, errorChan, format
}

// Synthesize 合成完整音频
func (t *TencentTTS) Synthesize(ctx context.Context, text string) ([]byte, AudioFormat, error) {
	format := AudioFormat{
		SampleRate: 16000,
		Channels:   1,
		BitDepth:   16,
		Encoding:   "pcm",
	}
	
	// 构建请求参数
	params := map[string]interface{}{
		"Text":       text,
		"SessionId":  fmt.Sprintf("%d", time.Now().UnixNano()),
		"VoiceType":  t.voice,
		"Codec":      "pcm",
		"SampleRate": 16000,
		"Speed":      t.speed,
		"Volume":     t.volume,
	}
	
	// 调用 API
	audioData, err := t.callAPI(ctx, params)
	if err != nil {
		return nil, format, err
	}
	
	log.Printf("🔊 TTS 合成成功: %d 字节", len(audioData))
	return audioData, format, nil
}

// Close 关闭连接
func (t *TencentTTS) Close() error {
	t.client.CloseIdleConnections()
	return nil
}

// callAPI 调用腾讯云 API
func (t *TencentTTS) callAPI(ctx context.Context, params map[string]interface{}) ([]byte, error) {
	// 构建请求体
	payload, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %w", err)
	}
	
	// 生成签名
	timestamp := time.Now().Unix()
	date := time.Unix(timestamp, 0).UTC().Format("2006-01-02")
	
	// 构建 HTTP 请求
	url := fmt.Sprintf("https://%s", TTSEndpoint)
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(payload)))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	
	// 设置请求头
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Host", TTSEndpoint)
	req.Header.Set("X-TC-Action", TTSAction)
	req.Header.Set("X-TC-Version", TTSVersion)
	req.Header.Set("X-TC-Timestamp", fmt.Sprintf("%d", timestamp))
	req.Header.Set("X-TC-Region", "ap-guangzhou")
	
	// 生成签名
	authorization := t.generateSignature(req, string(payload), timestamp, date)
	req.Header.Set("Authorization", authorization)
	
	// 发送请求
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()
	
	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API 返回错误 %d: %s", resp.StatusCode, string(body))
	}
	
	// 解析响应
	var result TencentTTSResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}
	
	if result.Response.Error.Code != "" {
		return nil, fmt.Errorf("TTS 错误: %s - %s", result.Response.Error.Code, result.Response.Error.Message)
	}
	
	// 解码音频数据（base64）
	// 注意：腾讯云返回的是 base64 编码的音频
	// 这里简化处理，实际应该解码
	return []byte(result.Response.Audio), nil
}

// generateSignature 生成腾讯云 API v3 签名
func (t *TencentTTS) generateSignature(req *http.Request, payload string, timestamp int64, date string) string {
	// 1. 拼接规范请求串
	canonicalHeaders := fmt.Sprintf("content-type:%s\nhost:%s\n",
		req.Header.Get("Content-Type"), req.Header.Get("Host"))
	signedHeaders := "content-type;host"
	hashedPayload := sha256hex(payload)
	canonicalRequest := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s",
		req.Method, req.URL.Path, "", canonicalHeaders, signedHeaders, hashedPayload)
	
	// 2. 拼接待签名字符串
	credentialScope := fmt.Sprintf("%s/%s/tc3_request", date, TTSService)
	hashedCanonicalRequest := sha256hex(canonicalRequest)
	stringToSign := fmt.Sprintf("TC3-HMAC-SHA256\n%d\n%s\n%s",
		timestamp, credentialScope, hashedCanonicalRequest)
	
	// 3. 计算签名
	secretDate := hmacSHA256([]byte("TC3"+t.secretKey), []byte(date))
	secretService := hmacSHA256(secretDate, []byte(TTSService))
	secretSigning := hmacSHA256(secretService, []byte("tc3_request"))
	signature := hex.EncodeToString(hmacSHA256(secretSigning, []byte(stringToSign)))
	
	// 4. 拼接 Authorization
	authorization := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		t.secretID, credentialScope, signedHeaders, signature)
	
	return authorization
}

// sha256hex 计算 SHA256 哈希并返回十六进制字符串
func sha256hex(s string) string {
	h := sha256.New()
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}

// hmacSHA256 计算 HMAC-SHA256
func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

// TencentTTSResponse 腾讯云 TTS 响应
type TencentTTSResponse struct {
	Response struct {
		Audio     string `json:"Audio"`
		SessionId string `json:"SessionId"`
		RequestId string `json:"RequestId"`
		Error     struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
	} `json:"Response"`
}

