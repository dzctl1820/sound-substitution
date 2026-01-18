package sip

import (
	"fmt"
	"go-sip/ai"
	"go-sip/speech"
	"log"
	"net"
	"sync"
	"time"
)

// Server 表示 SIP 服务器
type Server struct {
	udpConn      *net.UDPConn
	address      string
	port         int
	domain       string
	username     string

	dialogs      map[string]*Dialog
	dialogsMutex sync.RWMutex

	handlers     map[string]MessageHandler
	handlersLock sync.RWMutex

	running       bool
	stopChan      chan struct{}
	musicPlayer   interface{} // 允许任何类型以避免导入循环
	aiManager     interface{} // AI 管理器
	speechManager interface{} // 语音服务管理器
}

// MessageHandler 处理 SIP 消息
type MessageHandler func(*Server, *net.UDPAddr, *Message)

// NewServer 创建一个新的 SIP 服务器
func NewServer(address string, port int, domain, username string) *Server {
	return &Server{
		address:  address,
		port:     port,
		domain:   domain,
		username: username,
		dialogs:  make(map[string]*Dialog),
		handlers: make(map[string]MessageHandler),
		stopChan: make(chan struct{}),
	}
}

// Start 启动 SIP 服务器
func (s *Server) Start() error {
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", s.address, s.port))
	if err != nil {
		return fmt.Errorf("failed to resolve UDP address: %w", err)
	}

	s.udpConn, err = net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on UDP: %w", err)
	}

	s.running = true

	// 注册默认处理器
	s.registerDefaultHandlers()

	// 开始监听消息
	go s.listen()

	return nil
}

// Stop 停止 SIP 服务器
func (s *Server) Stop() error {
	s.running = false
	close(s.stopChan)

	if s.udpConn != nil {
		err := s.udpConn.Close()
		s.udpConn = nil
		return err
	}

	return nil
}

// listen 监听传入的 SIP 消息
func (s *Server) listen() {
	buffer := make([]byte, 8192)

	for s.running {
		s.udpConn.SetReadDeadline(time.Now().Add(1 * time.Second))

		n, addr, err := s.udpConn.ReadFromUDP(buffer)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			if s.running {
				log.Printf("Error reading from UDP: %v", err)
			}
			continue
		}

		if n > 0 {
			data := string(buffer[:n])
			message, err := ParseMessage(data)
			if err != nil {
				continue
			}

			s.handleMessage(addr, message)
		}
	}
}

// RegisterHandler 为特定的 SIP 方法注册处理器
func (s *Server) RegisterHandler(method string, handler MessageHandler) {
	s.handlersLock.Lock()
	defer s.handlersLock.Unlock()
	s.handlers[method] = handler
}

// registerDefaultHandlers 注册默认的 SIP 方法处理器
func (s *Server) registerDefaultHandlers() {
	s.RegisterHandler("REGISTER", handleRegister)
	s.RegisterHandler("INVITE", handleInvite)
	s.RegisterHandler("ACK", handleAck)
	s.RegisterHandler("BYE", handleBye)
	s.RegisterHandler("CANCEL", handleCancel)
	s.RegisterHandler("PUBLISH", handlePublish)
}

// handleMessage 将消息路由到适当的处理器
func (s *Server) handleMessage(addr *net.UDPAddr, message *Message) {
	s.handlersLock.RLock()
	handler, exists := s.handlers[message.Method]
	s.handlersLock.RUnlock()

	if exists && handler != nil {
		handler(s, addr, message)
	}
}

// SendMessage 发送 SIP 消息
func (s *Server) SendMessage(addr *net.UDPAddr, message *Message) error {
	data := message.String()
	_, err := s.udpConn.WriteToUDP([]byte(data), addr)
	if err != nil {
		return fmt.Errorf("failed to send SIP message: %w", err)
	}
	return nil
}

// GetDialog 通过 Call-ID 检索对话
func (s *Server) GetDialog(callID string) (*Dialog, bool) {
	s.dialogsMutex.RLock()
	defer s.dialogsMutex.RUnlock()
	dialog, exists := s.dialogs[callID]
	return dialog, exists
}

// SetDialog 存储对话
func (s *Server) SetDialog(callID string, dialog *Dialog) {
	s.dialogsMutex.Lock()
	defer s.dialogsMutex.Unlock()
	s.dialogs[callID] = dialog
}

// RemoveDialog 移除对话
func (s *Server) RemoveDialog(callID string) {
	s.dialogsMutex.Lock()
	defer s.dialogsMutex.Unlock()
	delete(s.dialogs, callID)
}

// GetPort 返回服务器端口
func (s *Server) GetPort() int {
	return s.port
}

// GetDomain 返回服务器域名
func (s *Server) GetDomain() string {
	return s.domain
}

// GetUsername 返回服务器用户名
func (s *Server) GetUsername() string {
	return s.username
}

// SetMusicPlayer 设置音乐播放器实例
func (s *Server) SetMusicPlayer(player interface{}) {
	s.musicPlayer = player
}

// GetMusicPlayer 返回音乐播放器实例
func (s *Server) GetMusicPlayer() interface{} {
	return s.musicPlayer
}

// SetAIManager 设置 AI 管理器实例
func (s *Server) SetAIManager(manager *ai.Manager) {
	s.aiManager = manager
}

// GetAIManager 返回 AI 管理器实例
func (s *Server) GetAIManager() *ai.Manager {
	if s.aiManager == nil {
		return nil
	}
	if am, ok := s.aiManager.(*ai.Manager); ok {
		return am
	}
	return nil
}

// SetSpeechManager 设置语音服务管理器实例
func (s *Server) SetSpeechManager(manager *speech.Manager) {
	s.speechManager = manager
}

// GetSpeechManager 返回语音服务管理器实例
func (s *Server) GetSpeechManager() *speech.Manager {
	if s.speechManager == nil {
		return nil
	}
	if sm, ok := s.speechManager.(*speech.Manager); ok {
		return sm
	}
	return nil
}
