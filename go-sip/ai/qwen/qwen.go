package qwen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

const (
	// 阿里云千问 API 端点
	DefaultBaseURL = "https://dashscope.aliyuncs.com/api/v1"
	
	// 默认模型
	DefaultModel = "qwen-turbo"
)

// Config AI 配置
type Config struct {
	Provider    string
	APIKey      string
	APISecret   string
	Model       string
	BaseURL     string
	Options     map[string]string
}

// ChatMessage 聊天消息
type ChatMessage struct {
	Role    string
	Content string
}

// AudioFormat 音频格式
type AudioFormat struct {
	SampleRate int
	Channels   int
	BitDepth   int
	Encoding   string
}

// QwenProvider 阿里云千问提供商
type QwenProvider struct {
	apiKey       string
	model        string
	baseURL      string
	client       *http.Client
	history      []ChatMessage
	systemPrompt string // 系统提示词
}

// NewQwenProvider 创建千问提供商实例
func NewQwenProvider(config *Config) (*QwenProvider, error) {
	if config.APIKey == "" {
		return nil, fmt.Errorf("千问 API Key 不能为空")
	}
	
	model := config.Model
	if model == "" {
		model = DefaultModel
	}
	
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	
	// 获取系统提示词
	systemPrompt := ""
	if config.Options != nil {
		if prompt, ok := config.Options["system_prompt"]; ok {
			systemPrompt = prompt
		}
	}
	
	// 如果没有配置系统提示词，使用默认值
	if systemPrompt == "" {
		systemPrompt = "你是一个友好、专业的AI语音助手。请用简洁、自然的语言回答用户的问题。回答要控制在50字以内，避免过长。"
	}
	
	log.Printf("🤖 AI 系统提示词: %s", systemPrompt)
	
	return &QwenProvider{
		apiKey:       config.APIKey,
		model:        model,
		baseURL:      baseURL,
		systemPrompt: systemPrompt,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		history: make([]ChatMessage, 0),
	}, nil
}

// GetName 返回提供商名称
func (p *QwenProvider) GetName() string {
	return "阿里云千问"
}

// Chat 发送文本消息并获取响应
func (p *QwenProvider) Chat(ctx context.Context, message string) (string, error) {
	// 构建请求
	reqBody := map[string]interface{}{
		"model": p.model,
		"input": map[string]interface{}{
			"messages": p.buildMessages(message),
		},
		"parameters": map[string]interface{}{
			"result_format": "message",
		},
	}
	
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}
	
	// 创建 HTTP 请求
	url := fmt.Sprintf("%s/services/aigc/text-generation/generation", p.baseURL)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("创建请求失败: %w", err)
	}
	
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	
	// 发送请求
	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()
	
	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}
	
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API 返回错误 %d: %s", resp.StatusCode, string(body))
	}
	
	// 解析响应
	var result QwenResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("解析响应失败: %w", err)
	}
	
	if result.Output.Choices == nil || len(result.Output.Choices) == 0 {
		return "", fmt.Errorf("响应中没有内容")
	}
	
	reply := result.Output.Choices[0].Message.Content
	
	// 更新历史记录
	p.history = append(p.history, ChatMessage{
		Role:    "user",
		Content: message,
	})
	p.history = append(p.history, ChatMessage{
		Role:    "assistant",
		Content: reply,
	})
	
	// 限制历史记录长度（保留最近 10 条）
	if len(p.history) > 20 {
		p.history = p.history[len(p.history)-20:]
	}
	
	log.Printf("🤖 千问回复: %s", reply)
	return reply, nil
}

// ChatStream 发送文本消息并获取流式响应
func (p *QwenProvider) ChatStream(ctx context.Context, message string) (<-chan string, <-chan error) {
	responseChan := make(chan string, 10)
	errorChan := make(chan error, 1)
	
	go func() {
		defer close(responseChan)
		defer close(errorChan)
		
		// 构建请求
		reqBody := map[string]interface{}{
			"model": p.model,
			"input": map[string]interface{}{
				"messages": p.buildMessages(message),
			},
			"parameters": map[string]interface{}{
				"result_format":    "message",
				"incremental_output": true,
			},
		}
		
		jsonData, err := json.Marshal(reqBody)
		if err != nil {
			errorChan <- fmt.Errorf("序列化请求失败: %w", err)
			return
		}
		
		// 创建 HTTP 请求（流式）
		url := fmt.Sprintf("%s/services/aigc/text-generation/generation", p.baseURL)
		req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
		if err != nil {
			errorChan <- fmt.Errorf("创建请求失败: %w", err)
			return
		}
		
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
		req.Header.Set("X-DashScope-SSE", "enable")
		
		// 发送请求
		resp, err := p.client.Do(req)
		if err != nil {
			errorChan <- fmt.Errorf("发送请求失败: %w", err)
			return
		}
		defer resp.Body.Close()
		
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			errorChan <- fmt.Errorf("API 返回错误 %d: %s", resp.StatusCode, string(body))
			return
		}
		
		// 读取流式响应
		decoder := json.NewDecoder(resp.Body)
		fullResponse := ""
		
		for {
			var result QwenResponse
			if err := decoder.Decode(&result); err != nil {
				if err == io.EOF {
					break
				}
				errorChan <- fmt.Errorf("解析流式响应失败: %w", err)
				return
			}
			
			if result.Output.Choices != nil && len(result.Output.Choices) > 0 {
				content := result.Output.Choices[0].Message.Content
				fullResponse = content
				responseChan <- content
			}
		}
		
		// 更新历史记录
		if fullResponse != "" {
			p.history = append(p.history, ChatMessage{
				Role:    "user",
				Content: message,
			})
			p.history = append(p.history, ChatMessage{
				Role:    "assistant",
				Content: fullResponse,
			})
		}
	}()
	
	return responseChan, errorChan
}

// SpeechToText 语音转文字（使用千问语音识别）
func (p *QwenProvider) SpeechToText(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	// TODO: 实现千问语音识别 API
	return "", fmt.Errorf("千问语音识别功能待实现")
}

// TextToSpeech 文字转语音（使用千问语音合成）
func (p *QwenProvider) TextToSpeech(ctx context.Context, text string) ([]byte, error) {
	// TODO: 实现千问语音合成 API
	return nil, fmt.Errorf("千问语音合成功能待实现")
}

// Close 关闭连接并清理资源
func (p *QwenProvider) Close() error {
	p.client.CloseIdleConnections()
	return nil
}

// ClearHistory 清空对话历史
func (p *QwenProvider) ClearHistory() {
	p.history = make([]ChatMessage, 0)
}

// buildMessages 构建消息列表
func (p *QwenProvider) buildMessages(newMessage string) []map[string]string {
	messages := make([]map[string]string, 0, len(p.history)+2)
	
	// 添加系统提示词（如果有）
	if p.systemPrompt != "" {
		messages = append(messages, map[string]string{
			"role":    "system",
			"content": p.systemPrompt,
		})
	}
	
	// 添加历史消息
	for _, msg := range p.history {
		messages = append(messages, map[string]string{
			"role":    msg.Role,
			"content": msg.Content,
		})
	}
	
	// 添加新消息
	messages = append(messages, map[string]string{
		"role":    "user",
		"content": newMessage,
	})
	
	return messages
}

// QwenResponse 千问 API 响应结构
type QwenResponse struct {
	Output struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	} `json:"output"`
	Usage struct {
		OutputTokens int `json:"output_tokens"`
		InputTokens  int `json:"input_tokens"`
	} `json:"usage"`
	RequestID string `json:"request_id"`
}
