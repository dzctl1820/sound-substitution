package volcengine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"golang.org/x/net/proxy"
)

const (
	// 豆包 ASR 端点 - 双向流式模式（优化版本）- 推荐使用
	ASREndpointBigModelAsync = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async"
	// 豆包 ASR 端点 - 双向流式模式
	ASREndpointBigModel = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel"
	// 豆包 ASR 端点 - 流式输入模式（准确率更高）
	ASREndpointNoStream = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_nostream"
)

// VolcengineASR 火山引擎语音识别
type VolcengineASR struct {
	appID       string
	accessToken string
	resourceID  string
	model       string
	language    string
	proxy       string   // HTTP/SOCKS5 代理
	dnsServers  []string // 自定义 DNS 服务器
	apiIP       string   // 直接指定 API IP
	mu          sync.Mutex
}

// NewVolcengineASR 创建火山引擎 ASR 实例
func NewVolcengineASR(config *Config) (*VolcengineASR, error) {
	if config.AppID == "" || config.AccessToken == "" {
		return nil, fmt.Errorf("火山引擎 ASR 需要 AppID 和 AccessToken")
	}
	
	model := config.ASRModel
	if model == "" {
		model = "bigmodel"
	}
	
	language := config.ASRLanguage
	if language == "" {
		language = "zh-CN"
	}
	
	resourceID := config.ASRResourceID
	if resourceID == "" {
		// 默认使用豆包流式语音识别模型2.0（并发版）
		// 模型1.0: volc.bigasr.sauc.duration (小时版) / volc.bigasr.sauc.concurrent (并发版)
		// 模型2.0: volc.seedasr.sauc.duration (小时版) / volc.seedasr.sauc.concurrent (并发版)
		resourceID = "volc.seedasr.sauc.concurrent"
	}
	
	log.Printf("🔍 使用 Resource ID: %s", resourceID)
	
	// 获取网络配置
	proxy := config.Proxy
	if proxy == "" && config.Options != nil {
		if p, ok := config.Options["proxy"]; ok {
			proxy = p
		}
	}
	if proxy != "" {
		log.Printf("🔍 使用代理: %s", proxy)
	}
	
	var dnsServers []string
	dnsStr := config.DNSServers
	if dnsStr == "" && config.Options != nil {
		if dns, ok := config.Options["dns_servers"]; ok {
			dnsStr = dns
		}
	}
	if dnsStr != "" {
		dnsServers = strings.Split(dnsStr, ",")
		log.Printf("🔍 使用自定义 DNS: %v", dnsServers)
	}
	
	apiIP := config.APIIP
	if apiIP == "" && config.Options != nil {
		if ip, ok := config.Options["api_ip"]; ok {
			apiIP = ip
		}
	}
	if apiIP != "" {
		log.Printf("🔍 直接使用 API IP: %s", apiIP)
	}
	
	return &VolcengineASR{
		appID:       config.AppID,
		accessToken: config.AccessToken,
		resourceID:  resourceID,
		model:       model,
		language:    language,
		proxy:       proxy,
		dnsServers:  dnsServers,
		apiIP:       apiIP,
	}, nil
}

// GetName 返回提供商名称
func (a *VolcengineASR) GetName() string {
	return "火山引擎语音识别"
}

// RecognizeStream 实时流式语音识别
func (a *VolcengineASR) RecognizeStream(ctx context.Context, audioStream <-chan []byte, format AudioFormat) (<-chan RecognitionResult, <-chan error) {
	resultChan := make(chan RecognitionResult, 10)
	errorChan := make(chan error, 1)
	
	go func() {
		defer close(resultChan)
		defer close(errorChan)
		
		// 创建 WebSocket 连接
		connectID := uuid.New().String()
		
		// 使用双向流式模式（优化版本）- 性能最优
		endpoint := ASREndpointBigModelAsync
		
		header := http.Header{}
		header.Set("X-Api-App-Key", a.appID)
		header.Set("X-Api-Access-Key", a.accessToken)
		header.Set("X-Api-Resource-Id", a.resourceID)
		header.Set("X-Api-Connect-Id", connectID)
		
		// 创建自定义 Dialer，支持代理和自定义 DNS
		dialer := &websocket.Dialer{
			HandshakeTimeout: 15 * time.Second,
		}
		
		// 配置网络拨号器
		netDialer := &net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		
		// 如果配置了自定义 DNS
		if len(a.dnsServers) > 0 {
			netDialer.Resolver = &net.Resolver{
				PreferGo: true,
				Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
					d := net.Dialer{Timeout: 5 * time.Second}
					// 尝试每个 DNS 服务器
					for _, dnsServer := range a.dnsServers {
						conn, err := d.DialContext(ctx, network, dnsServer+":53")
						if err == nil {
							log.Printf("✓ 使用 DNS 服务器: %s", dnsServer)
							return conn, nil
						}
						log.Printf("⚠️  DNS 服务器 %s 不可用: %v", dnsServer, err)
					}
					return nil, fmt.Errorf("所有 DNS 服务器均不可用")
				},
			}
		}
		
		// 如果配置了代理
		if a.proxy != "" {
			proxyURL, err := url.Parse(a.proxy)
			if err != nil {
				errorChan <- fmt.Errorf("解析代理 URL 失败: %w", err)
				return
			}
			
			if proxyURL.Scheme == "socks5" {
				// SOCKS5 代理
				log.Printf("🔗 使用 SOCKS5 代理: %s", a.proxy)
				dialer.NetDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					proxyDialer, err := proxy.SOCKS5("tcp", proxyURL.Host, nil, netDialer)
					if err != nil {
						return nil, fmt.Errorf("创建 SOCKS5 代理失败: %w", err)
					}
					return proxyDialer.Dial(network, addr)
				}
			} else {
				// HTTP/HTTPS 代理
				log.Printf("🔗 使用 HTTP 代理: %s", a.proxy)
				dialer.Proxy = http.ProxyURL(proxyURL)
				dialer.NetDialContext = netDialer.DialContext
			}
		} else {
			dialer.NetDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				log.Printf("🔗 正在连接: %s", addr)
				conn, err := netDialer.DialContext(ctx, network, addr)
				if err != nil {
					log.Printf("❌ 连接失败: %v", err)
					return nil, err
				}
				log.Printf("✓ TCP 连接成功: %s", addr)
				return conn, nil
			}
		}
		
		// 如果直接指定了 API IP，替换域名
		wsEndpoint := endpoint
		if a.apiIP != "" {
			log.Printf("🔗 使用直接 IP 地址: %s", a.apiIP)
			wsEndpoint = strings.Replace(endpoint, "openspeech.bytedance.com", a.apiIP, 1)
			// 需要在 header 中保留原始 Host
			header.Set("Host", "openspeech.bytedance.com")
		}
		
		log.Printf("🔗 开始 WebSocket 握手: %s", wsEndpoint)
		conn, resp, err := dialer.DialContext(ctx, wsEndpoint, header)
		if err != nil {
			if resp != nil {
				log.Printf("❌ WebSocket 握手失败:")
				log.Printf("  状态码: %d", resp.StatusCode)
				log.Printf("  状态: %s", resp.Status)
				
				// 读取响应体
				if resp.Body != nil {
					body := make([]byte, 1024)
					n, _ := resp.Body.Read(body)
					if n > 0 {
						log.Printf("  响应体: %s", string(body[:n]))
					}
					resp.Body.Close()
				}
			}
			errorChan <- fmt.Errorf("连接 WebSocket 失败: %w", err)
			return
		}
		defer conn.Close()
		
		logID := ""
		if resp != nil && resp.Header != nil {
			logID = resp.Header.Get("X-Tt-Logid")
		}
		log.Printf("✓ 已连接到豆包 ASR WebSocket (LogID: %s)", logID)
		
		// 根据官方文档构建请求参数
		startReq := map[string]interface{}{
			"user": map[string]interface{}{
				"uid": uuid.New().String(),
			},
			"audio": map[string]interface{}{
				"format":  "pcm",      // pcm / wav / ogg / mp3
				"codec":   "raw",      // raw(pcm) / opus
				"rate":    16000,      // 豆包 ASR 只支持 16000
				"bits":    16,
				"channel": 1,
			},
			"request": map[string]interface{}{
				"model_name":       "bigmodel",
				"enable_itn":       true,   // 文本规范化
				"enable_punc":      true,   // 启用标点
				"enable_ddc":       false,  // 语义顺滑
				"show_utterances":  true,   // 输出语音停顿、分句、分词信息
				"result_type":      "full", // full=全量返回, single=增量返回
			},
		}
		
		configData, _ := json.Marshal(startReq)
		
		// 压缩配置数据
		compressedConfig, err := CompressPayload(configData, CompressionGzip)
		if err != nil {
			errorChan <- fmt.Errorf("压缩配置数据失败: %w", err)
			return
		}
		
		// 创建全量客户端请求消息（使用二进制协议）
		// 注意：根据参考实现，full client request 也需要使用 POS_SEQUENCE 并带序列号
		startMsg := &Message{
			MsgType:       MsgTypeFullClientRequest,
			MsgTypeFlag:   MsgTypeFlagPositiveSeq,  // 使用正序列号
			Version:       Version1,
			HeaderSize:    HeaderSize4,
			Serialization: SerializationJSON,
			Compression:   CompressionGzip,
			Sequence:      1,  // 序列号从1开始
			Payload:       compressedConfig,
		}
		
		startMsgData, err := startMsg.Marshal()
		if err != nil {
			errorChan <- fmt.Errorf("创建启动消息失败: %w", err)
			return
		}
		
		if err := conn.WriteMessage(websocket.BinaryMessage, startMsgData); err != nil {
			errorChan <- fmt.Errorf("发送配置失败: %w", err)
			return
		}
		
		log.Printf("✓ 已发送 ASR 配置（二进制协议，序列号=1）")
		log.Printf("  配置内容: %s", string(configData))
		
		// 启动接收协程
		recvDone := make(chan struct{})
		hasReceivedResult := false
		go func() {
			defer close(recvDone)
			for {
				messageType, message, err := conn.ReadMessage()
				if err != nil {
					if !hasReceivedResult {
						log.Printf("⚠️  读取消息失败 (未收到识别结果): %v", err)
					} else {
						log.Printf("✓ ASR 连接正常关闭")
					}
					return
				}
				
				log.Printf("📨 收到消息: 类型=%d, 长度=%d", messageType, len(message))
				
				// 处理二进制协议消息
				if messageType == websocket.BinaryMessage {
					msg, err := ParseMessage(message)
					if err != nil {
						log.Printf("❌ 解析二进制消息失败: %v", err)
						log.Printf("   消息前32字节: %x", message[:min(32, len(message))])
						continue
					}
					
					log.Printf("✓ 解析成功: MsgType=%d, EventType=%d, PayloadSize=%d", 
						msg.MsgType, msg.EventType, len(msg.Payload))
					
					// 处理错误消息
					if msg.MsgType == MsgTypeError {
						log.Printf("❌ 收到错误消息:")
						log.Printf("   错误码: %d", msg.ErrorCode)
						log.Printf("   错误内容: %s", string(msg.Payload))
						errorChan <- fmt.Errorf("ASR 错误 (code=%d): %s", msg.ErrorCode, string(msg.Payload))
						return
					}
					
					// 解压 payload
					decompressedPayload, err := DecompressPayload(msg.Payload, msg.Compression)
					if err != nil {
						log.Printf("⚠️  解压 payload 失败: %v", err)
						decompressedPayload = msg.Payload // 使用原始数据
					}
					
					// 处理错误消息
					if msg.MsgType == MsgTypeError {
						log.Printf("❌ 收到错误消息: ErrorCode=%d", msg.ErrorCode)
						log.Printf("   错误详情: %s", string(decompressedPayload))
						
						var errResp map[string]interface{}
						if err := json.Unmarshal(decompressedPayload, &errResp); err == nil {
							log.Printf("   错误对象: %v", errResp)
						}
						return
					}
					
					// 处理 ASR 响应
					if msg.MsgType == MsgTypeFullServerResponse || msg.MsgType == MsgTypeFrontEndResultServer {
						var resp map[string]interface{}
						if err := json.Unmarshal(decompressedPayload, &resp); err != nil {
							log.Printf("⚠️  解析 ASR 响应 JSON 失败: %v", err)
							log.Printf("   Payload: %s", string(decompressedPayload))
							continue
						}
						
						log.Printf("📋 ASR 响应: %v", resp)
						
						// 检查是否有识别结果
						if result, ok := resp["result"].(map[string]interface{}); ok {
							if text, ok := result["text"].(string); ok && text != "" {
								hasReceivedResult = true
								// 检查是否是最终结果（通过 utterances 中的 definite 字段判断）
								isFinal := false
								if utterances, ok := result["utterances"].([]interface{}); ok && len(utterances) > 0 {
									// 检查最后一个 utterance 是否是 definite
									if lastUtterance, ok := utterances[len(utterances)-1].(map[string]interface{}); ok {
										if definite, ok := lastUtterance["definite"].(bool); ok {
											isFinal = definite
										}
									}
								}
								
								resultChan <- RecognitionResult{
									Text:       text,
									IsFinal:    isFinal,
									Confidence: 1.0,
								}
								
								if isFinal {
									log.Printf("🎤 ASR 最终结果: %s", text)
								} else {
									log.Printf("🎤 ASR 中间结果: %s", text)
								}
							}
						}
						
						// 检查错误
						if errMsg, ok := resp["error"].(string); ok && errMsg != "" {
							log.Printf("⚠️  ASR 错误: %s", errMsg)
							return
						}
					}
					
					// 检查是否结束
					if msg.EventType == EventType_ASREnded {
						log.Printf("✓ ASR 识别结束")
						return
					}
				} else if messageType == websocket.TextMessage {
					// 处理 JSON 消息（如果有）
					log.Printf("📨 收到文本消息: %s", string(message))
				}
			}
		}()
		
		// 辅助函数
		min := func(a, b int) int {
			if a < b {
				return a
			}
			return b
		}
		_ = min
		
		// 发送音频数据
		sequence := int32(2)  // 从2开始，因为配置消息用了序列号1
		for {
			select {
			case <-ctx.Done():
				// 发送结束标记（使用二进制协议）
				endMsg := CreateAudioOnlyMessage([]byte{}, MsgTypeFlagNegativeSeq, -sequence)
				conn.WriteMessage(websocket.BinaryMessage, endMsg)
				<-recvDone
				return
				
			case audioData, ok := <-audioStream:
				if !ok {
					// 发送结束标记
					log.Printf("📤 发送结束标记 (负包)")
					endMsg := CreateAudioOnlyMessage([]byte{}, MsgTypeFlagNegativeSeq, -sequence)
					conn.WriteMessage(websocket.BinaryMessage, endMsg)
					<-recvDone
					return
				}
				
				// 发送音频数据（使用二进制协议）
				audioMsg := CreateAudioOnlyMessage(audioData, MsgTypeFlagPositiveSeq, sequence)
				if err := conn.WriteMessage(websocket.BinaryMessage, audioMsg); err != nil {
					errorChan <- fmt.Errorf("发送音频数据失败: %w", err)
					return
				}
				
				// log.Printf("📤 已发送音频包 #%d: %d 字节", sequence, len(audioData))
				sequence++
			}
		}
	}()
	
	return resultChan, errorChan
}

// Recognize 识别完整音频
func (a *VolcengineASR) Recognize(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	// 优化：使用更小的包以加快首包发送和识别响应
	// 对于 16kHz 16bit mono: 100ms = 16000 * 2 * 0.1 = 3200 字节
	chunkDuration := 100 // ms (原来是 200ms)
	chunkSize := 3200    // 16kHz 16bit mono 100ms (原来是 6400)
	
	log.Printf("📦 音频分包: 总大小=%d字节, 包大小=%d字节 (%dms)", 
		len(audioData), chunkSize, chunkDuration)
	
	audioStream := make(chan []byte, 20) // 增加缓冲区
	
	// 在后台分包发送
	go func() {
		defer close(audioStream)
		
		for offset := 0; offset < len(audioData); offset += chunkSize {
			end := offset + chunkSize
			if end > len(audioData) {
				end = len(audioData)
			}
			
			chunk := audioData[offset:end]
			
			select {
			case audioStream <- chunk:
				// log.Printf("📤 发送音频包: %d-%d (%d字节)", offset, end, len(chunk))
			case <-ctx.Done():
				return
			}
			
			// 优化：减少发包间隔以加快传输
			if end < len(audioData) {
				time.Sleep(time.Duration(chunkDuration) * time.Millisecond)
			}
		}
		
		log.Printf("✓ 所有音频包已发送")
	}()
	
	resultChan, errorChan := a.RecognizeStream(ctx, audioStream, format)
	
	var fullText string
	var lastIsFinal bool
	timeout := time.After(20 * time.Second) // 增加超时时间到 20 秒
	
	for {
		select {
		case result, ok := <-resultChan:
			if !ok {
				// 通道关闭
				if fullText != "" {
					log.Printf("✓ ASR 识别完成: %s", fullText)
					return fullText, nil
				}
				log.Printf("⚠️  ASR 通道关闭但未收到结果")
				return "", fmt.Errorf("ASR 未返回识别结果")
			}
			// 保存最新的文本（包括中间结果）
			if result.Text != "" {
				fullText = result.Text
				lastIsFinal = result.IsFinal
				log.Printf("🎤 ASR 结果更新: %s (最终=%v)", fullText, lastIsFinal)
				// 如果收到最终结果,再等待一小段时间确保没有更多结果
				if lastIsFinal {
					time.Sleep(500 * time.Millisecond)
				}
			}
		case err := <-errorChan:
			if fullText != "" {
				log.Printf("⚠️  ASR 出错但已有结果: %s (错误: %v)", fullText, err)
				return fullText, nil
			}
			return "", fmt.Errorf("ASR 识别失败: %w", err)
		case <-timeout:
			if fullText != "" {
				log.Printf("⏱️  ASR 超时但已有结果: %s", fullText)
				return fullText, nil
			}
			return "", fmt.Errorf("ASR 识别超时（20秒内未收到结果）")
		case <-ctx.Done():
			if fullText != "" {
				log.Printf("⚠️  上下文取消但已有结果: %s", fullText)
				return fullText, nil
			}
			return "", fmt.Errorf("ASR 识别被取消: %w", ctx.Err())
		}
	}
}

// Close 关闭连接
func (a *VolcengineASR) Close() error {
	return nil
}

// RecognitionResult 识别结果
type RecognitionResult struct {
	Text       string
	IsFinal    bool
	Confidence float64
}

// ASRResponse 火山引擎 ASR 响应
type ASRResponse struct {
	Result struct {
		Text    string `json:"text"`
		IsFinal bool   `json:"is_final"`
	} `json:"result"`
	Error string `json:"error,omitempty"`
}
