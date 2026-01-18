package sip

import (
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-sip/audio"
	"go-sip/rtp"

	"github.com/google/uuid"
)

// Registration 存储用户注册信息
type Registration struct {
	Address    string
	Expires    time.Time
	Contact    string
	Registered time.Time
}

var (
	registrations     = make(map[string]*Registration)
	registrationMutex sync.RWMutex
)

// handleRegister 处理 SIP REGISTER 请求
func handleRegister(server *Server, addr *net.UDPAddr, message *Message) {
	from := message.GetFrom()
	contact := message.GetHeader("Contact")
	expires := 3600 // 默认过期时间

	// 解析 Expires 头
	if expiresStr := message.GetHeader("Expires"); expiresStr != "" {
		if n, err := strconv.Atoi(expiresStr); err == nil {
			expires = n
		}
	}

	// 从 From 头提取用户名
	username, err := extractUsername(from)
	if err != nil {
		sendResponse(server, addr, message, 400, "Bad Request", "")
		return
	}

	// 更新注册
	registrationMutex.Lock()
	if expires > 0 {
		registrations[username] = &Registration{
			Address:    addr.String(),
			Expires:    time.Now().Add(time.Duration(expires) * time.Second),
			Contact:    contact,
			Registered: time.Now(),
		}
		log.Printf("✓ 用户注册: %s", username)
	} else {
		delete(registrations, username)
		log.Printf("✓ 用户注销: %s", username)
	}
	registrationMutex.Unlock()

	// 发送 200 OK
	sendResponse(server, addr, message, 200, "OK", "")
}

// handleInvite 处理 SIP INVITE 请求
func handleInvite(server *Server, addr *net.UDPAddr, message *Message) {
	callID := message.GetCallID()
	from := message.GetFrom()
	to := message.GetTo()

	log.Printf("📞 收到新呼叫: %s -> %s (Call-ID: %s)", from, to, callID)

	// 检查对话是否已存在
	if dialog, exists := server.GetDialog(callID); exists {
		// 如果是已终止的对话，清理它
		if dialog.State == DialogTerminated {
			log.Printf("⚠️  发现已终止的对话，清理后重新创建")
			server.RemoveDialog(callID)
		} else if dialog.State == DialogEstablished {
			// 如果处于已建立状态，发送 200 OK
			sendResponse(server, addr, message, 200, "OK", "")
			return
		} else {
			// 其他状态，直接返回
			return
		}
	}

	// 提取联系人
	contact := message.GetHeader("Contact")
	if contact == "" {
		sendResponse(server, addr, message, 400, "Bad Request", "")
		return
	}

	// 创建新对话
	dialog := NewDialog(callID, from, to, contact)
	dialog.RemoteAddr = addr

	// 如果存在，从 INVITE 解析 SDP
	if message.Body != "" {
		sdp, err := ParseSDP(message.Body)
		if err != nil {
			log.Printf("❌ SDP 解析失败: %v", err)
			sendResponse(server, addr, message, 488, "Not Acceptable Here", "")
			return
		}
		dialog.RemoteSDP = sdp
		
		// 强制使用SIP消息来源地址,解决NAT穿透问题
		// 客户端SDP中的地址通常是内网地址,无法从公网访问
		dialog.RemoteRTPAddr = addr.IP.String()
		log.Printf("🔍 客户端RTP地址: SDP=%s, 实际使用=%s (SIP来源)", 
			sdp.Connection.Address, dialog.RemoteRTPAddr)

		// 查找音频媒体并选择最佳编解码器
		var audioMedia *SDPMedia
		for _, media := range sdp.Media {
			if media.Type == "audio" {

				// 从 rtpmap 属性查找编解码器信息
				codecMap := make(map[string]string) // 负载类型 -> 编解码器名称
				for _, attr := range media.Attributes {
					if attr.Name == "rtpmap" {
						parts := strings.Fields(attr.Value)
						if len(parts) >= 2 {
							pt := parts[0]
							codecInfo := parts[1]
							codecMap[pt] = codecInfo
							log.Printf("  负载 %s: %s", pt, codecInfo)
						}
					}
				}

				// 选择服务器支持的编解码器: PCMU (0) 或 PCMA (8)
				selectedCodec := ""
				selectedPT := ""

				// 首先检查 PCMU (负载类型 0)
				for _, pt := range media.Codecs {
					if pt == "0" {
						codecInfo := codecMap[pt]
						if codecInfo == "" {
							codecInfo = "PCMU/8000" // PT 0 的默认值
						}
						if strings.Contains(strings.ToUpper(codecInfo), "PCMU") {
							selectedCodec = codecInfo
							selectedPT = pt
							break
						}
					}
				}

				// 如果没有 PCMU，检查 PCMA (负载类型 8)
				if selectedCodec == "" {
					for _, pt := range media.Codecs {
						if pt == "8" {
							codecInfo := codecMap[pt]
							if codecInfo == "" {
								codecInfo = "PCMA/8000" // PT 8 的默认值
							}
							if strings.Contains(strings.ToUpper(codecInfo), "PCMA") {
								selectedCodec = codecInfo
								selectedPT = pt
								break
							}
						}
					}
				}

				if selectedCodec != "" {
					media.Codec = selectedCodec
					media.Format = selectedPT
					audioMedia = media
					break
				}
			}
		}

		if audioMedia == nil {
			log.Printf("❌ 未找到支持的音频编解码器")
			sendResponse(server, addr, message, 488, "Not Acceptable Here", "")
			return
		}

		dialog.RemoteRTPPort = audioMedia.Port
		dialog.RemoteSDP.Media = []*SDPMedia{audioMedia}
		log.Printf("✓ 音频: %s @ %s:%d", audioMedia.Codec, dialog.RemoteRTPAddr, dialog.RemoteRTPPort)
		
		// 检查客户端是否请求 SRTP (RTP/SAVP)
		if audioMedia.Protocol == "RTP/SAVP" || audioMedia.Protocol == "RTP/SAVPF" {
			log.Printf("❌ 客户端请求 SRTP (%s)，但服务器不支持", audioMedia.Protocol)
			log.Printf("💡 提示：请在客户端配置中禁用 SRTP/加密要求")
			sendResponse(server, addr, message, 488, "Not Acceptable Here", "")
			return
		}
	}

	// 生成本地 SDP
	// 使用配置的域名(公网IP)作为SDP地址,而不是自动检测的内网IP
	localIP := server.GetDomain()
	log.Printf("🔍 server.GetDomain() = '%s'", localIP)
	
	// 如果域名是localhost或空,才使用自动检测
	if localIP == "localhost" || localIP == "" || localIP == "0.0.0.0" {
		localIP = getLocalIPForClient(addr.IP.String())
		log.Printf("⚠️  使用自动检测的IP: %s", localIP)
	} else {
		log.Printf("✓ 使用配置的域名作为SDP地址: %s", localIP)
	}

	protocol := "RTP/AVP" // 使用普通 RTP
	log.Printf("使用 RTP 协议: %s", protocol)

	localSDP := GenerateSDPWithProtocol(server.GetPort(), "server", localIP, protocol)
	dialog.LocalSDP = localSDP
	dialog.LocalTag = uuid.New().String()

	// 使用本地标签更新 To 头
	dialog.RemoteTag = message.GetFromTag()

	// 发送 100 Trying
	sendResponse(server, addr, message, 100, "Trying", "")

	// 发送不带 SDP 的 180 Ringing（标准做法）
	ringingResponse := NewResponse(180, "Ringing", message, "")
	ringingResponse.Headers["To"] = addTag(dialog.RemoteTo, dialog.LocalTag)
	ringingResponse.Headers["Contact"] = fmt.Sprintf("<sip:%s@%s:%d>", server.GetUsername(), localIP, server.GetPort())
	server.SendMessage(addr, ringingResponse)

	// 短暂延迟模拟振铃
	time.Sleep(500 * time.Millisecond)

	// 在发送 200 OK 之前创建 RTP 会话
	rtpSender, rtpSession, err := createRTPSessionForDialog(dialog)
	if err != nil {
		log.Printf("❌ RTP 会话创建失败: %v", err)
		sendResponse(server, addr, message, 500, "Internal Server Error", "")
		return
	}

	// 在对话中存储 RTP 发送器和会话
	dialog.RTPSender = rtpSender
	dialog.RTPSession = rtpSession

	// 创建并启动音频录制器 - 已暂停
	// recorder := audio.NewAudioRecorder()
	// recordingFile := audio.GetRecordingFilePath(callID)
	// err = recorder.StartRecording(recordingFile)
	// if err != nil {
	// 	log.Printf("⚠️  录制启动失败: %v", err)
	// } else {
	// 	dialog.AudioRecorder = recorder
	// 	log.Printf("📼 录制: %s", recordingFile)
	// }

	// 预先配置音乐播放器（但不启动）
	musicPlayer := server.GetMusicPlayer()
	if musicPlayer != nil {
		if mp, ok := musicPlayer.(*audio.MusicPlayer); ok {
			mp.SetDialog(dialog)
			mp.SetRTPSender(dialog.RTPSender)
		}
	}

	// 发送带有 SDP 的 200 OK
	sdpContent := localSDP.String()
	log.Printf("📤 发送 SDP 给客户端:\n%s", sdpContent)
	
	response := NewResponse(200, "OK", message, sdpContent)
	// 添加 To 标签
	response.Headers["To"] = addTag(dialog.RemoteTo, dialog.LocalTag)
	// 使用实际服务器地址更新 Contact
	contactIP := localIP
	response.Headers["Contact"] = fmt.Sprintf("<sip:%s@%s:%d>", server.GetUsername(), contactIP, server.GetPort())

	server.SendMessage(addr, response)

	dialog.State = DialogConfirmed
	server.SetDialog(callID, dialog)

	log.Printf("✓ 呼叫已接受")
}

// handleAck 处理 SIP ACK 请求
func handleAck(server *Server, addr *net.UDPAddr, message *Message) {
	callID := message.GetCallID()

	dialog, exists := server.GetDialog(callID)
	if !exists {
		return
	}

	// 检查对话是否已经终止（防止竞态条件）
	if dialog.State == DialogTerminated {
		return
	}

	dialog.State = DialogEstablished
	log.Printf("✓ 通话已建立")

	// 检查是否启用智能语音对话
	speechManager := server.GetSpeechManager()
	aiManager := server.GetAIManager()
	
	enableVoiceConversation := false
	if speechManager != nil && aiManager != nil {
		// 直接检查初始化状态，不需要类型断言
		asrInit := speechManager.IsASRInitialized()
		ttsInit := speechManager.IsTTSInitialized()
		aiInit := aiManager.IsInitialized()
		
		log.Printf("🔍 检查语音对话条件:")
		log.Printf("  ASR 已初始化: %v", asrInit)
		log.Printf("  TTS 已初始化: %v", ttsInit)
		log.Printf("  AI 已初始化: %v", aiInit)
		
		if asrInit && ttsInit && aiInit {
			enableVoiceConversation = true
			log.Printf("✓ 满足智能语音对话条件")
		} else {
			log.Printf("⚠️  不满足智能语音对话条件")
		}
	}

	// 设置 RTP 接收回调
	if dialog.RTPSession != nil {
		if session, ok := dialog.RTPSession.(*rtp.Session); ok {
			// 如果启用智能语音对话
			if enableVoiceConversation {
				log.Printf("🎙️  启用智能语音对话模式")
				
				// 创建语音对话处理器
				voiceHandler := NewVoiceConversationHandler(
					dialog,
					speechManager,
					aiManager,
				)
				voiceHandler.Start()
				
				// 设置 RTP 接收回调
				session.OnPacketReceived = func(packet *rtp.Packet) {
					// 将音频数据传递给语音对话处理器
					if len(packet.Payload) > 0 {
						voiceHandler.ProcessAudioPacket(packet.Payload)
					}
				}
				
				// 保存处理器以便后续清理
				dialog.AudioRecorder = voiceHandler
				
			} else {
				// 传统模式：录制音频 - 已暂停
				// if recorder, ok := dialog.AudioRecorder.(*audio.AudioRecorder); ok {
				// 	session.OnPacketReceived = func(packet *rtp.Packet) {
				// 		// 将 RTP 负载传递给录制器
				// 		if err := recorder.ProcessRTPPacket(packet.Payload); err != nil {
				// 			log.Printf("⚠️  录制失败: %v", err)
				// 		}
				// 	}
				// 	log.Printf("✓ 录制已启动")
				// }
			}
		}
	}

	// 在智能语音对话模式下，发送静音包以保持 RTP 连接
	if enableVoiceConversation {
		go func() {
			time.Sleep(200 * time.Millisecond)
			
			// 再次检查对话状态
			if dialog.State == DialogTerminated {
				return
			}
			
			// 启动静音包发送器
			if rtpSession, ok := dialog.RTPSession.(*rtp.Session); ok {
				startSilencePacketSender(dialog, rtpSession)
			}
		}()
	}
	
	// 延迟启动音频播放，给移动端设备留出时间初始化媒体引擎 - 已暂停
	// musicPlayer := server.GetMusicPlayer()
	// if musicPlayer != nil {
	// 	if mp, ok := musicPlayer.(*audio.MusicPlayer); ok {
	// 		// 音乐播放器已在 INVITE 处理中配置好
	// 		// 使用 goroutine 异步延迟启动，避免阻塞 ACK 响应
	// 		go func() {
	// 			time.Sleep(200 * time.Millisecond)
	// 			
	// 			// 再次检查对话状态（防止在延迟期间被终止）
	// 			if dialog.State == DialogTerminated {
	// 				return
	// 			}
	// 			
	// 			err := mp.Play()
	// 			if err != nil {
	// 				log.Printf("❌ 播放失败: %v", err)
	// 			} else {
	// 				log.Printf("🎵 播放音乐")
	// 			}
	// 		}()
	// 	}
	// }

	// 检查 RTP 接收状态（静默检查，不输出日志）
	go func() {
		time.Sleep(1 * time.Second)
		if dialog.State == DialogTerminated {
			return
		}
		// 静默检查，不输出日志
	}()
}

// handleBye 处理 SIP BYE 请求
func handleBye(server *Server, addr *net.UDPAddr, message *Message) {
	callID := message.GetCallID()

	dialog, exists := server.GetDialog(callID)
	if !exists {
		sendResponse(server, addr, message, 200, "OK", "")
		return
	}

	// 检查对话是否已经终止
	if dialog.State == DialogTerminated {
		sendResponse(server, addr, message, 200, "OK", "")
		return
	}

	log.Printf("📞 开始清理通话资源: %s", callID)

	// 立即标记为终止状态（防止其他协程继续操作）
	dialog.State = DialogTerminated
	
	// 停止静音包发送器
	if dialog.SilenceSenderStop != nil {
		select {
		case <-dialog.SilenceSenderStop:
			// 已经关闭
		default:
			close(dialog.SilenceSenderStop)
		}
		dialog.SilenceSenderStop = nil
	}
	
	// 清理暂停通道
	if dialog.SilenceSenderPause != nil {
		select {
		case <-dialog.SilenceSenderPause:
			// 清空通道
		default:
		}
		dialog.SilenceSenderPause = nil
	}

	// 停止语音对话处理器（如果存在）
	if voiceHandler, ok := dialog.AudioRecorder.(*VoiceConversationHandler); ok {
		voiceHandler.Stop()
		log.Printf("🛑 智能语音对话已停止")
		dialog.AudioRecorder = nil
	}

	// 立即停止音乐播放（同步操作）
	musicPlayer := server.GetMusicPlayer()
	if musicPlayer != nil {
		if mp, ok := musicPlayer.(*audio.MusicPlayer); ok {
			if mp.IsPlaying() {
				mp.Stop()
			}
		}
	}

	// 停止音频录制
	if dialog.AudioRecorder != nil {
		if recorder, ok := dialog.AudioRecorder.(*audio.AudioRecorder); ok {
			recorder.StopRecording()
		}
		dialog.AudioRecorder = nil
	}

	// 立即关闭 RTP 会话以释放端口并停止发送
	if dialog.RTPSession != nil {
		if session, ok := dialog.RTPSession.(interface{ Stop() }); ok {
			session.Stop()
		}
		dialog.RTPSession = nil
	}
	
	// 清理 RTP 发送器引用
	dialog.RTPSender = nil

	// 从对话列表中移除
	server.RemoveDialog(callID)

	// 发送 200 OK 响应
	sendResponse(server, addr, message, 200, "OK", "")
	log.Printf("✓ 通话已结束，资源已清理，可以接受新的通话")
}

// handleCancel 处理 SIP CANCEL 请求
func handleCancel(server *Server, addr *net.UDPAddr, message *Message) {
	callID := message.GetCallID()

	dialog, exists := server.GetDialog(callID)
	if exists {
		log.Printf("📞 开始清理取消的通话资源: %s", callID)
		
		dialog.State = DialogTerminated
		
		// 停止静音包发送器
		if dialog.SilenceSenderStop != nil {
			select {
			case <-dialog.SilenceSenderStop:
				// 已经关闭
			default:
				close(dialog.SilenceSenderStop)
			}
			dialog.SilenceSenderStop = nil
		}
		
		// 清理暂停通道
		if dialog.SilenceSenderPause != nil {
			select {
			case <-dialog.SilenceSenderPause:
				// 清空通道
			default:
			}
			dialog.SilenceSenderPause = nil
		}
		
		// 停止语音对话处理器（如果存在）
		if voiceHandler, ok := dialog.AudioRecorder.(*VoiceConversationHandler); ok {
			voiceHandler.Stop()
			dialog.AudioRecorder = nil
		}

		// 关闭 RTP 会话以释放端口
		if dialog.RTPSession != nil {
			if session, ok := dialog.RTPSession.(interface{ Stop() }); ok {
				session.Stop()
			}
			dialog.RTPSession = nil
		}
		
		// 清理 RTP 发送器引用
		dialog.RTPSender = nil

		server.RemoveDialog(callID)
	}

	// 如果配置了音乐播放，停止播放
	musicPlayer := server.GetMusicPlayer()
	if musicPlayer != nil {
		if mp, ok := musicPlayer.(*audio.MusicPlayer); ok {
			if mp.IsPlaying() {
				mp.Stop()
			}
		}
	}

	sendResponse(server, addr, message, 200, "OK", "")
	sendResponse(server, addr, message, 487, "Request Terminated", "")
	log.Printf("✓ 呼叫已取消，资源已清理")
}

// handlePublish 处理 SIP PUBLISH 请求
func handlePublish(server *Server, addr *net.UDPAddr, message *Message) {
	sendResponse(server, addr, message, 200, "OK", "")
}

// sendResponse 发送 SIP 响应
func sendResponse(server *Server, addr *net.UDPAddr, request *Message, statusCode int, reasonPhrase, body string) {
	response := NewResponse(statusCode, reasonPhrase, request, body)
	err := server.SendMessage(addr, response)
	if err != nil {
		log.Printf("Failed to send response: %v", err)
	}
}

// extractUsername 从 From/To 头提取用户名
func extractUsername(header string) (string, error) {
	// 解析头，如: "Alice" <sip:alice@example.com>;tag=123456
	// 或: sip:alice@example.com

	// 查找 sip:
	sipIdx := strings.Index(header, "sip:")
	if sipIdx == -1 {
		return "", fmt.Errorf("头中未找到 sip: URI")
	}

	uriStr := header[sipIdx+4:]

	// 查找 URI 结尾
	end := strings.IndexAny(uriStr, ";>")
	if end == -1 {
		end = len(uriStr)
	}

	uri := uriStr[:end]

	// 提取用户名 (@ 之前的部分)
	atIdx := strings.Index(uri, "@")
	if atIdx == -1 {
		return uri, nil
	}

	return uri[:atIdx], nil
}

// addTag 向头值添加标签
func addTag(header, tag string) string {
	if strings.Contains(header, "tag=") {
		return header // 已有标签
	}
	return header + ";tag=" + tag
}

// GetRegistration 通过用户名返回注册信息
func GetRegistration(username string) (*Registration, bool) {
	registrationMutex.RLock()
	defer registrationMutex.RUnlock()
	reg, exists := registrations[username]
	return reg, exists
}

// createRTPSessionForDialog 为对话创建 RTP 会话并返回发送器包装器和会话
func createRTPSessionForDialog(dialog *Dialog) (RTPSender, *rtp.Session, error) {
	// 使用本地 SDP 的端口和地址
	localRTPPort := 15000
	// 始终绑定到 0.0.0.0 以确保可以在所有网卡上发送/接收
	localRTPAddr := "0.0.0.0"
	
	if dialog.LocalSDP != nil {
		if len(dialog.LocalSDP.Media) > 0 {
			localRTPPort = dialog.LocalSDP.Media[0].Port
			log.Printf("使用 SDP 的 RTP 端口: %d", localRTPPort)
		}
		// 注意：我们不使用 SDP 中的地址来绑定，而是使用 0.0.0.0
		// SDP 中的地址仅用于告知客户端我们的公网 IP
		log.Printf("RTP 会话将绑定到: %s:%d (监听所有网卡)", localRTPAddr, localRTPPort)
	}

	// 尝试创建 RTP 会话，如果端口被占用则尝试其他端口
	var rtpSession *rtp.Session
	var err error
	maxRetries := 10
	
	for i := 0; i < maxRetries; i++ {
		rtpSession, err = rtp.NewSession(localRTPAddr, localRTPPort)
		if err == nil {
			break
		}
		
		// 如果端口被占用，尝试下一个端口
		if strings.Contains(err.Error(), "address already in use") {
			localRTPPort++
			// 更新 SDP 中的端口
			if dialog.LocalSDP != nil && len(dialog.LocalSDP.Media) > 0 {
				dialog.LocalSDP.Media[0].Port = localRTPPort
			}
			continue
		}
		
		// 其他错误，直接返回
		return nil, nil, fmt.Errorf("创建 RTP 会话失败: %w", err)
	}
	
	if err != nil {
		return nil, nil, fmt.Errorf("创建 RTP 会话失败（尝试了 %d 个端口）: %w", maxRetries, err)
	}

	// 设置远程地址
	remoteAddr, remotePort := dialog.GetRemoteRTPAddress()
	if remoteAddr == "" || remotePort == 0 {
		rtpSession.Stop()
		return nil, nil, fmt.Errorf("无效的远程 RTP 地址")
	}

	err = rtpSession.SetRemoteAddress(remoteAddr, remotePort)
	if err != nil {
		rtpSession.Stop()
		return nil, nil, fmt.Errorf("设置远程 RTP 地址失败: %w", err)
	}

	// 启动会话
	err = rtpSession.Start()
	if err != nil {
		rtpSession.Stop()
		return nil, nil, fmt.Errorf("启动 RTP 会话失败: %w", err)
	}

	log.Printf("✓ RTP: %s:%d -> %s:%d", localRTPAddr, localRTPPort, remoteAddr, remotePort)
	log.Printf("🔍 RTP 会话已启动，等待接收来自 %s:%d 的音频包...", remoteAddr, remotePort)

	// 返回发送器包装器和会话
	return &rtpSessionSender{session: rtpSession}, rtpSession, nil
}

// rtpSessionSender 包装 rtp.Session 以实现 audio.RTPSender 接口
type rtpSessionSender struct {
	session *rtp.Session
}

func (s *rtpSessionSender) Send(packet interface{}) error {
	// 将 map 转换为 rtp.Packet
	if packetMap, ok := packet.(map[string]interface{}); ok {
		// 提取头
		headerMap, _ := packetMap["header"].(map[string]interface{})

		// 提取负载
		payload, _ := packetMap["payload"].([]byte)

		// 创建 RTP 数据包
		rtpPacket := &rtp.Packet{
			Header: &rtp.Header{
				Version:      headerMap["version"].(uint8),
				Padding:      headerMap["padding"].(bool),
				HasExtension: headerMap["hasExtension"].(bool),
				CSRCCount:    headerMap["csrcCount"].(uint8),
				Marker:       headerMap["marker"].(bool),
				PayloadType:  headerMap["payloadType"].(uint8),
				SequenceNum:  uint16(headerMap["sequenceNum"].(uint16)),
				Timestamp:    uint32(headerMap["timestamp"].(uint32)),
				SSRC:         uint32(headerMap["ssrc"].(uint32)),
			},
			Payload: payload,
		}

		return s.session.Send(rtpPacket)
	}

	return fmt.Errorf("无效的数据包类型")
}

// getLocalIPForClient 返回可以到达客户端的本地 IP 地址
func getLocalIPForClient(clientIP string) string {
	// 解析客户端 IP 以确定网络
	client := net.ParseIP(clientIP)
	if client == nil {
		return getLocalIP()
	}

	// 获取所有网络接口
	ifaces, err := net.Interfaces()
	if err != nil {
		return getLocalIP()
	}

	// 查找可以到达客户端的接口
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
				if ipnet.IP.To4() != nil {
					// 检查客户端是否在同一子网
					if ipnet.Contains(client) {
						log.Printf("找到与客户端 %s 在同一子网的本地 IP %s", clientIP, ipnet.IP.String())
						return ipnet.IP.String()
					}
				}
			}
		}
	}

	// 回退到默认方法
	return getLocalIP()
}

// getLocalIP 返回本地 IP 地址
func getLocalIP() string {
	// 尝试通过连接到公共地址获取出站 IP
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		// 回退: 尝试获取所有接口
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			return "127.0.0.1"
		}
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
				if ipnet.IP.To4() != nil {
					// 优先选择 10.x, 172.x, 192.168.x 地址
					ip := ipnet.IP.String()
					if strings.HasPrefix(ip, "10.") ||
						strings.HasPrefix(ip, "192.168.") ||
						strings.HasPrefix(ip, "172.") {
						return ip
					}
				}
			}
		}
		return "127.0.0.1"
	}
	defer conn.Close()

	localAddr := conn.LocalAddr().(*net.UDPAddr)
	return localAddr.IP.String()
}

// isReachableIP 检查 IP 地址是否可达（不是虚拟网卡或不可路由的地址）
func isReachableIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}

	// 检查是否是私有地址范围
	if ip.IsLoopback() {
		return true // 回环地址总是可达的
	}

	// 检查是否是常见的虚拟网卡地址
	// 198.18.0.0/15 是用于基准测试的地址范围
	if strings.HasPrefix(ipStr, "198.18.") || strings.HasPrefix(ipStr, "198.19.") {
		log.Printf("⚠️  检测到基准测试地址范围 (198.18.x.x)，可能是虚拟网卡")
		return false
	}

	// 检查是否是 169.254.x.x (APIPA/链路本地地址)
	if strings.HasPrefix(ipStr, "169.254.") {
		log.Printf("⚠️  检测到链路本地地址 (169.254.x.x)")
		return false
	}

	// 其他私有地址范围认为是可达的
	if strings.HasPrefix(ipStr, "10.") ||
		strings.HasPrefix(ipStr, "192.168.") ||
		strings.HasPrefix(ipStr, "172.") {
		return true
	}

	// 公网地址认为是可达的
	return true
}

// isPrivateIP 检查是否是私有IP地址
func isPrivateIP(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	
	// 检查私有地址范围
	privateRanges := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
	}
	
	for _, cidr := range privateRanges {
		_, ipnet, _ := net.ParseCIDR(cidr)
		if ipnet.Contains(ip) {
			return true
		}
	}
	
	return false
}

// isSameNetwork 检查两个IP是否在同一网段
func isSameNetwork(ip1, ip2 net.IP) bool {
	// 获取本地所有网络接口
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	
	// 检查ip2是否在某个本地网络接口的网段中
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok {
				// 如果ip2在这个网段中,检查ip1是否也在
				if ipnet.Contains(ip2) && ipnet.Contains(ip1) {
					return true
				}
			}
		}
	}
	
	return false
}

// startSilencePacketSender 启动静音包发送器以保持 RTP 连接
func startSilencePacketSender(dialog *Dialog, rtpSession *rtp.Session) {
	log.Printf("🔇 启动静音包发送器以保持 RTP 连接")
	
	// 创建控制通道
	dialog.SilenceSenderStop = make(chan struct{})
	dialog.SilenceSenderPause = make(chan bool, 1)
	
	// PCMU 静音值是 0xFF (μ-law 编码的零值)
	silencePayload := make([]byte, 160) // 20ms @ 8kHz
	for i := range silencePayload {
		silencePayload[i] = 0xFF
	}
	
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	
	seqNum := uint16(0)
	timestamp := uint32(0)
	ssrc := uint32(time.Now().UnixNano() & 0xFFFFFFFF)
	
	// 发送前 5 个包以建立流
	for i := 0; i < 5; i++ {
		packet := &rtp.Packet{
			Header: &rtp.Header{
				Version:      2,
				Padding:      false,
				HasExtension: false,
				CSRCCount:    0,
				Marker:       i == 0,
				PayloadType:  0, // PCMU
				SequenceNum:  seqNum,
				Timestamp:    timestamp,
				SSRC:         ssrc,
			},
			Payload: silencePayload,
		}
		
		if err := rtpSession.Send(packet); err != nil {
			log.Printf("❌ 发送静音包失败: %v", err)
			return
		}
		
		seqNum++
		timestamp += 160
	}
	
	log.Printf("✓ 已发送初始静音包")
	
	isPaused := false
	
	// 持续发送静音包
	for {
		select {
		case <-dialog.SilenceSenderStop:
			log.Printf("🔇 停止静音包发送器")
			return
			
		case pause := <-dialog.SilenceSenderPause:
			isPaused = pause
			if pause {
				log.Printf("⏸️  暂停静音包发送器")
			} else {
				log.Printf("▶️  恢复静音包发送器")
			}
			
		case <-ticker.C:
			// 检查对话状态
			if dialog.State == DialogTerminated {
				log.Printf("🔇 对话已终止，停止静音包发送器")
				return
			}
			
			// 如果暂停，跳过发送
			if isPaused {
				continue
			}
			
			packet := &rtp.Packet{
				Header: &rtp.Header{
					Version:      2,
					Padding:      false,
					HasExtension: false,
					CSRCCount:    0,
					Marker:       false,
					PayloadType:  0, // PCMU
					SequenceNum:  seqNum,
					Timestamp:    timestamp,
					SSRC:         ssrc,
				},
				Payload: silencePayload,
			}
			
			if err := rtpSession.Send(packet); err != nil {
				if strings.Contains(err.Error(), "session is stopped") {
					log.Printf("🔇 RTP 会话已停止，停止静音包发送器")
					return
				}
				log.Printf("⚠️  发送静音包失败: %v", err)
				return
			}
			
			seqNum++
			timestamp += 160
			
			// 每 50 个包记录一次
			if seqNum%50 == 0 {
				log.Printf("🔇 静音包 #%d", seqNum)
			}
		}
	}
}

