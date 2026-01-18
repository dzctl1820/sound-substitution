package tencent

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
)

// TencentASR 腾讯云语音识别
type TencentASR struct {
	appID     string
	secretID  string
	secretKey string
	model     string
	language  string
}

// NewTencentASR 创建腾讯云 ASR 实例
func NewTencentASR(config *Config) (*TencentASR, error) {
	if config.AppID == "" || config.SecretID == "" || config.SecretKey == "" {
		return nil, fmt.Errorf("腾讯云 ASR 需要 AppID、SecretID 和 SecretKey")
	}
	
	model := config.ASRModel
	if model == "" {
		model = "16k_zh" // 默认 16k 中文模型
	}
	
	language := config.ASRLanguage
	if language == "" {
		language = "zh"
	}
	
	return &TencentASR{
		appID:     config.AppID,
		secretID:  config.SecretID,
		secretKey: config.SecretKey,
		model:     model,
		language:  language,
	}, nil
}

// GetName 返回提供商名称
func (a *TencentASR) GetName() string {
	return "腾讯云语音识别"
}

// RecognizeStream 实时流式语音识别
func (a *TencentASR) RecognizeStream(ctx context.Context, audioStream <-chan []byte, format AudioFormat) (<-chan RecognitionResult, <-chan error) {
	resultChan := make(chan RecognitionResult, 10)
	errorChan := make(chan error, 1)
	
	go func() {
		defer close(resultChan)
		defer close(errorChan)
		
		// 生成签名和 WebSocket URL
		wsURL, err := a.generateWebSocketURL()
		if err != nil {
			errorChan <- fmt.Errorf("生成 WebSocket URL 失败: %w", err)
			return
		}
		
		// 连接 WebSocket
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			errorChan <- fmt.Errorf("连接 WebSocket 失败: %w", err)
			return
		}
		defer conn.Close()
		
		log.Printf("✓ 已连接到腾讯云 ASR WebSocket")
		
		// 启动接收协程
		go func() {
			for {
				_, message, err := conn.ReadMessage()
				if err != nil {
					if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
						errorChan <- fmt.Errorf("读取消息失败: %w", err)
					}
					return
				}
				
				// 解析响应
				var resp TencentASRResponse
				if err := json.Unmarshal(message, &resp); err != nil {
					log.Printf("⚠️  解析 ASR 响应失败: %v", err)
					continue
				}
				
				// 处理识别结果
				if resp.Code != 0 {
					log.Printf("⚠️  ASR 错误: %s (code: %d)", resp.Message, resp.Code)
					continue
				}
				
				if resp.Result.SliceType == 2 { // 最终结果
					if resp.Result.VoiceTextStr != "" {
						resultChan <- RecognitionResult{
							Text:       resp.Result.VoiceTextStr,
							IsFinal:    true,
							Confidence: 1.0,
						}
						log.Printf("🎤 ASR 最终结果: %s", resp.Result.VoiceTextStr)
					}
				} else if resp.Result.SliceType == 1 { // 中间结果
					if resp.Result.VoiceTextStr != "" {
						resultChan <- RecognitionResult{
							Text:       resp.Result.VoiceTextStr,
							IsFinal:    false,
							Confidence: 0.8,
						}
					}
				}
			}
		}()
		
		// 发送音频数据
		for {
			select {
			case <-ctx.Done():
				// 发送结束标志
				conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"end"}`))
				return
				
			case audioData, ok := <-audioStream:
				if !ok {
					// 音频流结束
					conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"end"}`))
					return
				}
				
				// 将音频数据编码为 base64
				audioBase64 := base64.StdEncoding.EncodeToString(audioData)
				
				// 构建请求
				req := map[string]interface{}{
					"type": "data",
					"data": audioBase64,
				}
				
				reqJSON, _ := json.Marshal(req)
				if err := conn.WriteMessage(websocket.TextMessage, reqJSON); err != nil {
					errorChan <- fmt.Errorf("发送音频数据失败: %w", err)
					return
				}
			}
		}
	}()
	
	return resultChan, errorChan
}

// Recognize 识别完整音频
func (a *TencentASR) Recognize(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	// 创建音频流通道
	audioStream := make(chan []byte, 1)
	audioStream <- audioData
	close(audioStream)
	
	// 调用流式识别
	resultChan, errorChan := a.RecognizeStream(ctx, audioStream, format)
	
	// 收集结果
	var fullText string
	for {
		select {
		case result, ok := <-resultChan:
			if !ok {
				return fullText, nil
			}
			if result.IsFinal {
				fullText = result.Text
			}
		case err := <-errorChan:
			return fullText, err
		case <-ctx.Done():
			return fullText, ctx.Err()
		}
	}
}

// Close 关闭连接
func (a *TencentASR) Close() error {
	return nil
}

// generateWebSocketURL 生成 WebSocket URL 和签名
func (a *TencentASR) generateWebSocketURL() (string, error) {
	timestamp := time.Now().Unix()
	expired := timestamp + 3600
	
	// 构建签名原串
	signStr := fmt.Sprintf("asr.cloud.tencent.com/asr/v2/%s?expired=%d&secretid=%s&timestamp=%d",
		a.appID, expired, a.secretID, timestamp)
	
	// 计算签名
	mac := hmac.New(sha1.New, []byte(a.secretKey))
	mac.Write([]byte(signStr))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	
	// 构建 WebSocket URL
	wsURL := fmt.Sprintf("wss://asr.cloud.tencent.com/asr/v2/%s?expired=%d&secretid=%s&timestamp=%d&signature=%s&engine_model_type=%s",
		a.appID,
		expired,
		url.QueryEscape(a.secretID),
		timestamp,
		url.QueryEscape(signature),
		a.model,
	)
	
	return wsURL, nil
}

// TencentASRResponse 腾讯云 ASR 响应
type TencentASRResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	VoiceID string `json:"voice_id"`
	Result  struct {
		SliceType    int    `json:"slice_type"`    // 0=开始 1=中间 2=结束
		VoiceTextStr string `json:"voice_text_str"` // 识别文本
		Index        int    `json:"index"`
		StartTime    int    `json:"start_time"`
		EndTime      int    `json:"end_time"`
	} `json:"result"`
}

