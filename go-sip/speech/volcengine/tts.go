package volcengine

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	TTSEndpoint = "wss://openspeech.bytedance.com/api/v3/tts/bidirection"
)

// VolcengineTTS 火山引擎语音合成
type VolcengineTTS struct {
	appID       string
	accessToken string
	resourceID  string
	voice       string
	speed       int
	volume      int
	format      string
	mu          sync.Mutex
}

// NewVolcengineTTS 创建火山引擎 TTS 实例
func NewVolcengineTTS(config *Config) (*VolcengineTTS, error) {
	if config.AppID == "" || config.AccessToken == "" {
		return nil, fmt.Errorf("火山引擎 TTS 需要 AppID 和 AccessToken")
	}
	
	voice := config.TTSVoice
	if voice == "" {
		voice = "zh_female_qingxin"
	}
	
	speed := config.TTSSpeed
	if speed == 0 {
		speed = 1
	}
	
	volume := config.TTSVolume
	if volume == 0 {
		volume = 1
	}
	
	format := config.TTSFormat
	if format == "" {
		format = "pcm"
	}
	
	resourceID := config.TTSResourceID
	if resourceID == "" {
		// 根据音色自动选择 ResourceID
		resourceID = VoiceToResourceID(voice)
		log.Printf("🔍 自动选择 ResourceID: '%s' (音色: '%s')", resourceID, voice)
	} else {
		log.Printf("🔍 使用配置的 ResourceID: '%s' (音色: '%s')", resourceID, voice)
	}
	
	log.Printf("🔍 TTS 初始化参数:")
	log.Printf("  AppID: '%s'", config.AppID)
	log.Printf("  AccessToken: '%s'", config.AccessToken)
	log.Printf("  ResourceID: '%s'", resourceID)
	log.Printf("  Voice: '%s'", voice)
	log.Printf("  Format: '%s'", format)
	
	return &VolcengineTTS{
		appID:       config.AppID,
		accessToken: config.AccessToken,
		resourceID:  resourceID,
		voice:       voice,
		speed:       speed,
		volume:      volume,
		format:      format,
	}, nil
}

// VoiceToResourceID 根据音色选择 ResourceID
func VoiceToResourceID(voice string) string {
	// S_ 开头的是声音复刻音色（ICL）
	if len(voice) > 2 && voice[:2] == "S_" {
		// 默认使用声音复刻 2.0
		return "seed-icl-2.0"
	}
	
	// saturn_ 开头的是声音复刻 2.0 音色
	if strings.HasPrefix(voice, "saturn_") {
		return "seed-icl-2.0"
	}
	
	// BV 开头的是豆包语音合成模型（在线音色）
	if len(voice) >= 2 && voice[:2] == "BV" {
		// 检查是否是 V2 版本或 24k 版本
		if strings.Contains(voice, "_V2_") || strings.Contains(voice, "_24k_") {
			return "seed-tts-2.0" // 豆包 TTS 2.0
		}
		// 普通 BV 音色使用 1.0
		return "seed-tts-1.0" // 豆包 TTS 1.0
	}
	
	// zh_ 开头的是传统音色名称
	if len(voice) >= 3 && voice[:3] == "zh_" {
		// 如果包含 _bigtts 后缀，使用豆包 TTS
		if strings.HasSuffix(voice, "_bigtts") {
			return "seed-tts-2.0"
		}
		// 如果包含 _saturn 说明是声音复刻 2.0
		if strings.Contains(voice, "_saturn") {
			return "seed-icl-2.0"
		}
		// 默认使用豆包 TTS 1.0
		return "seed-tts-1.0"
	}
	
	// 默认使用豆包 TTS 1.0
	return "seed-tts-1.0"
}

// GetName 返回提供商名称
func (t *VolcengineTTS) GetName() string {
	return "火山引擎语音合成"
}

// SynthesizeStream 流式语音合成
func (t *VolcengineTTS) SynthesizeStream(ctx context.Context, text string) (<-chan []byte, <-chan error, AudioFormat) {
	audioChan := make(chan []byte, 10)
	errorChan := make(chan error, 1)
	
	format := AudioFormat{
		SampleRate: 16000,
		Channels:   1,
		BitDepth:   16,
		Encoding:   t.format,
	}
	
	go func() {
		defer close(audioChan)
		defer close(errorChan)
		
		// 创建 WebSocket 连接
		header := http.Header{}
		header.Set("X-Api-App-Key", t.appID)
		header.Set("X-Api-Access-Key", t.accessToken)
		header.Set("X-Api-Resource-Id", t.resourceID)
		header.Set("X-Api-Connect-Id", uuid.New().String())
		
		// 创建自定义 Dialer，使用公共 DNS 服务器
		dialer := &websocket.Dialer{
			NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				// 使用自定义 DNS 解析器（使用公共 DNS）
				resolver := &net.Resolver{
					PreferGo: true,
					Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
						d := net.Dialer{Timeout: 10 * time.Second}
						// 使用阿里云公共 DNS 223.5.5.5 或 Google DNS 8.8.8.8
						return d.DialContext(ctx, network, "223.5.5.5:53")
					},
				}
				
				// 解析主机名
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				
				ips, err := resolver.LookupHost(ctx, host)
				if err != nil {
					log.Printf("❌ DNS 解析失败 (使用 223.5.5.5): %v", err)
					// 尝试使用 Google DNS
					resolver.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
						d := net.Dialer{Timeout: 10 * time.Second}
						return d.DialContext(ctx, network, "8.8.8.8:53")
					}
					ips, err = resolver.LookupHost(ctx, host)
					if err != nil {
						return nil, fmt.Errorf("DNS 解析失败: %w", err)
					}
				}
				
				log.Printf("✓ DNS 解析成功: %s -> %v", host, ips)
				
				// 使用解析后的 IP 连接
				d := net.Dialer{Timeout: 10 * time.Second}
				return d.DialContext(ctx, network, net.JoinHostPort(ips[0], port))
			},
			HandshakeTimeout: 15 * time.Second,
		}
		
		conn, resp, err := dialer.DialContext(ctx, TTSEndpoint, header)
		if err != nil {
			if resp != nil {
				log.Printf("❌ TTS WebSocket 握手失败:")
				log.Printf("  状态码: %d", resp.StatusCode)
				log.Printf("  状态: %s", resp.Status)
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
		
		logID := resp.Header.Get("X-Tt-Logid")
		log.Printf("✓ 已连接到火山引擎 TTS WebSocket (LogID: %s)", logID)
		log.Printf("  Endpoint: %s", TTSEndpoint)
		log.Printf("  AppID: %s", t.appID)
		log.Printf("  ResourceID: %s", t.resourceID)
		log.Printf("  Voice: %s", t.voice)
		
		// 启动连接
		log.Printf("📤 发送 StartConnection 请求...")
		if err := StartConnection(conn); err != nil {
			errorChan <- fmt.Errorf("启动连接失败: %w", err)
			return
		}
		
		// 等待连接建立
		log.Printf("⏳ 等待 ConnectionStarted 事件...")
		if _, err := WaitForEvent(conn, MsgTypeFullServerResponse, EventType_ConnectionStarted); err != nil {
			errorChan <- fmt.Errorf("等待连接建立失败: %w", err)
			return
		}
		log.Printf("✓ 连接已建立")
		
		defer func() {
			log.Printf("📤 发送 FinishConnection 请求...")
			FinishConnection(conn)
			log.Printf("⏳ 等待 ConnectionFinished 事件...")
			WaitForEvent(conn, MsgTypeFullServerResponse, EventType_ConnectionFinished)
			log.Printf("✓ 连接已关闭")
		}()
		
		// 启动会话
		sessionID := uuid.New().String()
		
		// 根据 Resource ID 和音色选择 namespace
		namespace := "BidirectionalTTS" // 默认
		
		// 根据文档：https://www.volcengine.com/docs/6561/1221431
		if strings.Contains(t.resourceID, "seed-icl") {
			// 声音复刻使用 ICL namespace
			namespace = "ICL"
			log.Printf("🔍 使用 ICL namespace (声音复刻)")
		} else if strings.Contains(t.resourceID, "seed-tts-2") {
			// Seed TTS 2.0 使用 SeedTTS namespace
			namespace = "SeedTTS"
			log.Printf("🔍 使用 SeedTTS namespace (豆包 TTS 2.0)")
		} else if strings.Contains(t.resourceID, "seed-tts-1") || strings.Contains(t.resourceID, "volc.service_type") {
			// Seed TTS 1.0 使用 BidirectionalTTS namespace
			namespace = "BidirectionalTTS"
			log.Printf("🔍 使用 BidirectionalTTS namespace (豆包 TTS 1.0)")
		}
		
		// 如果音色是 S_ 开头（声音复刻），强制使用 ICL namespace
		if strings.HasPrefix(t.voice, "S_") {
			namespace = "ICL"
			log.Printf("🔍 音色是 S_ 开头（声音复刻），使用 ICL namespace")
		}
		
		// 如果音色是 saturn_ 开头，强制使用 ICL namespace
		if strings.HasPrefix(t.voice, "saturn_") {
			namespace = "ICL"
			log.Printf("🔍 音色是 saturn_ 开头，使用 ICL namespace")
		}
		
		startReq := map[string]interface{}{
			"user": map[string]interface{}{
				"uid": uuid.New().String(),
			},
			"namespace": namespace,
			"req_params": map[string]interface{}{
				"speaker": t.voice,
				"audio_params": map[string]interface{}{
					"format":      t.format,
					"sample_rate": 16000,
				},
			},
		}
		
		payload, _ := json.Marshal(startReq)
		log.Printf("📤 发送 StartSession 请求 (SessionID: %s, Namespace: %s)...", sessionID, namespace)
		log.Printf("  配置: %s", string(payload))
		if err := StartSession(conn, payload, sessionID); err != nil {
			errorChan <- fmt.Errorf("启动会话失败: %w", err)
			return
		}
		
		// 等待会话启动
		log.Printf("⏳ 等待 SessionStarted 事件...")
		if _, err := WaitForEvent(conn, MsgTypeFullServerResponse, EventType_SessionStarted); err != nil {
			errorChan <- fmt.Errorf("等待会话启动失败: %w", err)
			return
		}
		log.Printf("✓ 会话已启动")
		
		// 启动接收协程
		recvDone := make(chan struct{})
		go func() {
			defer close(recvDone)
			for {
				msg, err := ReceiveMessage(conn)
				if err != nil {
					log.Printf("⚠️  TTS 接收消息失败: %v", err)
					return
				}
				
				// log.Printf("📨 TTS 收到消息: MsgType=%d, EventType=%d, PayloadSize=%d", 
				// 	msg.MsgType, msg.EventType, len(msg.Payload))
				
				// 如果是错误消息，打印详细信息
				if msg.MsgType == MsgTypeError {
					log.Printf("❌ TTS 错误消息:")
					log.Printf("  ErrorCode: %d", msg.ErrorCode)
					log.Printf("  Payload: %s", string(msg.Payload))
					errorChan <- fmt.Errorf("TTS 错误 (code=%d): %s", msg.ErrorCode, string(msg.Payload))
					return
				}
				
				// 接收音频数据
				if msg.MsgType == MsgTypeAudioOnlyServer {
					if len(msg.Payload) > 0 {
						// log.Printf("🔊 收到 TTS 音频数据: %d 字节", len(msg.Payload))
						audioChan <- msg.Payload
					}
				}
				
				// 检查事件
				if msg.EventType == EventType_SessionFinished {
					log.Printf("✓ TTS 会话结束")
					return
				}
				if msg.EventType == EventType_TTSEnded {
					log.Printf("✓ TTS 合成结束")
					return
				}
				if msg.EventType == EventType_SessionFailed {
					log.Printf("❌ TTS 会话失败")
					if len(msg.Payload) > 0 {
						log.Printf("  失败原因: %s", string(msg.Payload))
					}
					return
				}
			}
		}()
		
		// 发送文本请求（逐字发送以实现流式效果）
		go func() {
			ticker := time.NewTicker(5 * time.Millisecond)
			defer ticker.Stop()
			
			runes := []rune(text)
			log.Printf("📝 开始发送 TTS 文本: %d 个字符", len(runes))
			
			for i, char := range runes {
				ttsReq := map[string]interface{}{
					"user": map[string]interface{}{
						"uid": uuid.New().String(),
					},
					"namespace": "BidirectionalTTS",
					"req_params": map[string]interface{}{
						"text":    string(char),
						"speaker": t.voice,
						"audio_params": map[string]interface{}{
							"format":      t.format,
							"sample_rate": 16000,
						},
					},
				}
				
				payload, _ := json.Marshal(ttsReq)
				if err := TaskRequest(conn, payload, sessionID); err != nil {
					log.Printf("⚠️  发送 TTS 请求失败 (字符 %d/%d): %v", i+1, len(runes), err)
					return
				}
				
				if (i+1)%10 == 0 || i == len(runes)-1 {
					// log.Printf("📤 已发送 %d/%d 个字符", i+1, len(runes))
				}
				
				<-ticker.C
			}
			
			log.Printf("✓ 所有文本已发送，结束会话")
			// 结束会话
			FinishSession(conn, sessionID)
		}()
		
		// 等待接收完成
		<-recvDone
	}()
	
	return audioChan, errorChan, format
}

// Synthesize 合成完整音频
func (t *VolcengineTTS) Synthesize(ctx context.Context, text string) ([]byte, AudioFormat, error) {
	format := AudioFormat{
		SampleRate: 16000,
		Channels:   1,
		BitDepth:   16,
		Encoding:   t.format,
	}
	
	audioChan, errorChan, _ := t.SynthesizeStream(ctx, text)
	
	var audioData []byte
	for {
		select {
		case chunk, ok := <-audioChan:
			if !ok {
				log.Printf("🔊 TTS 合成成功: %d 字节", len(audioData))
				return audioData, format, nil
			}
			audioData = append(audioData, chunk...)
		case err := <-errorChan:
			return audioData, format, err
		case <-ctx.Done():
			return audioData, format, ctx.Err()
		}
	}
}

// Close 关闭连接
func (t *VolcengineTTS) Close() error {
	return nil
}
