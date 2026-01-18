package rtp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"time"
)

// Session 表示 RTP 会话
type Session struct {
	LocalAddr     *net.UDPAddr
	LocalConn     *net.UDPConn
	RemoteAddr    *net.UDPAddr
	SSRC          uint32
	SequenceNum   uint16
	Timestamp     uint32
	Started       bool
	Stopped       bool
	StopChan      chan struct{}

	ReceiveChan   chan *Packet
	SendChan      chan *Packet

	Stats         *SessionStats
	StatsMutex    sync.RWMutex
	
	// 音频录制回调
	OnPacketReceived func(*Packet)
}

// SessionStats 包含会话统计信息
type SessionStats struct {
	PacketsReceived uint64
	PacketsSent     uint64
	BytesReceived   uint64
	BytesSent       uint64
	PacketsLost     uint64
	LastReceived    time.Time
	LastSent        time.Time
}

// Packet 表示 RTP 数据包
type Packet struct {
	Header      *Header
	Payload     []byte
}

// Header 表示 RTP 数据包头
type Header struct {
	Version        uint8
	Padding        bool
	HasExtension   bool
	CSRCCount      uint8
	Marker         bool
	PayloadType    uint8
	SequenceNum    uint16
	Timestamp      uint32
	SSRC           uint32
	CSRC           []uint32
	HeaderExtension *Extension
}

// Extension 表示 RTP 头扩展
type Extension struct {
	Profile    uint16
	Header     []byte
}

// NewSession 创建新的 RTP 会话
func NewSession(localAddr string, localPort int) (*Session, error) {
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", localAddr, localPort))
	if err != nil {
		return nil, fmt.Errorf("failed to resolve UDP address: %w", err)
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on UDP: %w", err)
	}

	session := &Session{
		LocalAddr:   addr,
		LocalConn:   conn,
		SSRC:        generateSSRC(),
		SequenceNum: uint16(time.Now().UnixNano() & 0xFFFF),
		Timestamp:   uint32(time.Now().UnixNano() / 1000000 * 8), // 近似值
		StopChan:    make(chan struct{}),
		ReceiveChan: make(chan *Packet, 100),
		SendChan:    make(chan *Packet, 100),
		Stats: &SessionStats{
			LastReceived: time.Now(),
			LastSent:     time.Now(),
		},
	}

	return session, nil
}

// Start 启动 RTP 会话
func (s *Session) Start() error {
	if s.Started {
		return errors.New("session already started")
	}

	s.Started = true
	s.Stopped = false
	s.StopChan = make(chan struct{})

	// 启动接收器
	go s.receiveLoop()

	// 启动发送器
	go s.sendLoop()

	return nil
}

// Stop 停止 RTP 会话
func (s *Session) Stop() {
	if !s.Started || s.Stopped {
		return
	}

	log.Printf("🔌 停止 RTP 会话: %s", s.LocalAddr.String())

	s.Stopped = true
	
	// 安全地关闭 StopChan
	select {
	case <-s.StopChan:
		// 已经关闭
	default:
		close(s.StopChan)
	}

	// 关闭 UDP 连接以释放端口
	if s.LocalConn != nil {
		s.LocalConn.Close()
		s.LocalConn = nil
	}

	// 安全地关闭 channels（使用 defer recover 防止 panic）
	func() {
		defer func() {
			recover()
		}()
		close(s.ReceiveChan)
		close(s.SendChan)
	}()

	// 清理回调
	s.OnPacketReceived = nil
	
	// 清理远程地址
	s.RemoteAddr = nil

	s.Started = false
	
	log.Printf("✓ RTP 会话已停止，端口 %d 已释放", s.LocalAddr.Port)
}

// SetRemoteAddress 设置远程 RTP 地址
func (s *Session) SetRemoteAddress(address string, port int) error {
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", address, port))
	if err != nil {
		return fmt.Errorf("failed to resolve remote address: %w", err)
	}
	s.RemoteAddr = addr
	return nil
}



// receiveLoop 接收 RTP 数据包
func (s *Session) receiveLoop() {
	buffer := make([]byte, 1500) // MTU size
	packetsReceived := 0
	
	log.Printf("🎧 RTP 接收循环已启动，监听 %s", s.LocalAddr.String())

	for !s.Stopped {
		s.LocalConn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))

		n, addr, err := s.LocalConn.ReadFromUDP(buffer)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			if s.Stopped {
				break
			}
			continue
		}

		if n > 0 {
			packetsReceived++
			
			// 每收到前10个包或每100个包记录一次
			if packetsReceived <= 10 || packetsReceived%100 == 0 {
				log.Printf("📥 收到 RTP 包 #%d: %d 字节 from %s", packetsReceived, n, addr.String())
			}
			
			packet, err := ParsePacket(buffer[:n])
			if err != nil {
				continue
			}

			// 始终更新远程地址以支持 NAT 穿透
			// 客户端可能从不同的端口发送数据（NAT 映射）
			if s.RemoteAddr == nil || s.RemoteAddr.String() != addr.String() {
				if s.RemoteAddr != nil && s.RemoteAddr.String() != addr.String() {
					log.Printf("🔄 更新 RTP 远程地址: %s -> %s", s.RemoteAddr.String(), addr.String())
				}
				s.RemoteAddr = addr
			}

			// 更新统计信息
			s.StatsMutex.Lock()
			s.Stats.PacketsReceived++
			s.Stats.BytesReceived += uint64(n)
			s.Stats.LastReceived = time.Now()
			s.StatsMutex.Unlock()

			// 调用录制回调（如果设置）
			if s.OnPacketReceived != nil {
				s.OnPacketReceived(packet)
			}

			// 发送到接收通道
			select {
			case s.ReceiveChan <- packet:
			case <-s.StopChan:
				// 会话已停止，退出
				return
			default:
				// 通道满，丢弃包
			}
		}
	}
}

// sendLoop 发送 RTP 数据包
func (s *Session) sendLoop() {
	packetsSent := 0
	lastLoggedAddr := ""
	
	for {
		select {
		case packet, ok := <-s.SendChan:
			if !ok {
				return
			}

			data := packet.Bytes()
			
			if s.RemoteAddr == nil {
				continue
			}

			_, err := s.LocalConn.WriteToUDP(data, s.RemoteAddr)
			if err != nil {
				continue
			}
			
			packetsSent++
			
			// 记录前几个包的发送地址，帮助调试
			if packetsSent <= 3 || (packetsSent <= 10 && s.RemoteAddr.String() != lastLoggedAddr) {
				log.Printf("📤 发送 RTP 包 #%d 到 %s", packetsSent, s.RemoteAddr.String())
				lastLoggedAddr = s.RemoteAddr.String()
			}

			// 更新统计信息
			s.StatsMutex.Lock()
			s.Stats.PacketsSent++
			s.Stats.BytesSent += uint64(len(data))
			s.Stats.LastSent = time.Now()
			s.StatsMutex.Unlock()

		case <-s.StopChan:
			return
		}
	}
}

// Send 发送 RTP 数据包
func (s *Session) Send(packet *Packet) error {
	if s.Stopped {
		return errors.New("session is stopped")
	}

	select {
	case s.SendChan <- packet:
		return nil
	default:
		return errors.New("send channel is full")
	}
}

// Receive 接收 RTP 数据包
func (s *Session) Receive(timeout time.Duration) (*Packet, error) {
	if s.Stopped {
		return nil, errors.New("session is stopped")
	}

	select {
	case packet := <-s.ReceiveChan:
		return packet, nil
	case <-time.After(timeout):
		return nil, errors.New("receive timeout")
	}
}

// GetStats 返回会话统计信息
func (s *Session) GetStats() *SessionStats {
	s.StatsMutex.RLock()
	defer s.StatsMutex.RUnlock()

	return &SessionStats{
		PacketsReceived: s.Stats.PacketsReceived,
		PacketsSent:     s.Stats.PacketsSent,
		BytesReceived:   s.Stats.BytesReceived,
		BytesSent:       s.Stats.BytesSent,
		PacketsLost:     s.Stats.PacketsLost,
		LastReceived:    s.Stats.LastReceived,
		LastSent:        s.Stats.LastSent,
	}
}

// generateSSRC 生成随机 SSRC
func generateSSRC() uint32 {
	return uint32(time.Now().UnixNano() & 0xFFFFFFFF)
}

// ParsePacket 解析 RTP 数据包
func ParsePacket(data []byte) (*Packet, error) {
	if len(data) < 12 {
		return nil, errors.New("RTP packet too short")
	}

	packet := &Packet{
		Header: &Header{},
	}

	// 解析第一个字节
	firstByte := data[0]
	packet.Header.Version = (firstByte >> 6) & 0x03
	packet.Header.Padding = (firstByte & 0x20) != 0
	packet.Header.HasExtension = (firstByte & 0x10) != 0
	packet.Header.CSRCCount = firstByte & 0x0F

	// 解析第二个字节
	secondByte := data[1]
	packet.Header.Marker = (secondByte & 0x80) != 0
	packet.Header.PayloadType = secondByte & 0x7F

	// 解析序列号
	packet.Header.SequenceNum = binary.BigEndian.Uint16(data[2:4])

	// 解析时间戳
	packet.Header.Timestamp = binary.BigEndian.Uint32(data[4:8])

	// 解析 SSRC
	packet.Header.SSRC = binary.BigEndian.Uint32(data[8:12])

	// 计算头长度
	headerLen := 12 + int(packet.Header.CSRCCount)*4

	// 如果存在则解析 CSRC 列表
	if packet.Header.CSRCCount > 0 {
		offset := 12
		for i := uint8(0); i < packet.Header.CSRCCount; i++ {
			csrc := binary.BigEndian.Uint32(data[offset : offset+4])
			packet.Header.CSRC = append(packet.Header.CSRC, csrc)
			offset += 4
		}
	}

	// 如果存在则解析扩展
	if packet.Header.HasExtension {
		if len(data) < headerLen+4 {
			return nil, errors.New("RTP packet too short for extension")
		}
		extLen := binary.BigEndian.Uint16(data[headerLen+2 : headerLen+4])
		totalExtLen := int(extLen) * 4
		if len(data) < headerLen+4+totalExtLen {
			return nil, errors.New("RTP packet too short for extension data")
		}
		packet.Header.HeaderExtension = &Extension{
			Profile: binary.BigEndian.Uint16(data[headerLen : headerLen+2]),
			Header:  data[headerLen+4 : headerLen+4+totalExtLen],
		}
		headerLen += 4 + totalExtLen
	}

	// 提取负载
	if len(data) > headerLen {
		packet.Payload = data[headerLen:]
	}

	return packet, nil
}

// Bytes 返回 RTP 数据包的字节表示
func (p *Packet) Bytes() []byte {
	// 计算头长度
	csrcLen := len(p.Header.CSRC) * 4
	extLen := 0
	if p.Header.HasExtension {
		if p.Header.HeaderExtension != nil {
			extLen = 4 + len(p.Header.HeaderExtension.Header)
		} else {
			extLen = 4
		}
	}
	headerLen := 12 + csrcLen + extLen

	// 分配缓冲区
	data := make([]byte, headerLen+len(p.Payload))

	// 第一个字节
	firstByte := byte(p.Header.Version<<6) |
		boolToByte(p.Header.Padding)<<5 |
		boolToByte(p.Header.HasExtension)<<4 |
		byte(len(p.Header.CSRC))
	data[0] = firstByte

	// 第二个字节
	secondByte := byte(0)
	if p.Header.Marker {
		secondByte |= 0x80
	}
	secondByte |= p.Header.PayloadType
	data[1] = secondByte

	// 序列号
	binary.BigEndian.PutUint16(data[2:4], p.Header.SequenceNum)

	// 时间戳
	binary.BigEndian.PutUint32(data[4:8], p.Header.Timestamp)

	// SSRC
	binary.BigEndian.PutUint32(data[8:12], p.Header.SSRC)

	// CSRC
	offset := 12
	for _, csrc := range p.Header.CSRC {
		binary.BigEndian.PutUint32(data[offset:offset+4], csrc)
		offset += 4
	}

	// 扩展
	if p.Header.HasExtension {
		if p.Header.HeaderExtension != nil {
			extLenWords := uint16(len(p.Header.HeaderExtension.Header) / 4)
			binary.BigEndian.PutUint16(data[offset:offset+2], p.Header.HeaderExtension.Profile)
			binary.BigEndian.PutUint16(data[offset+2:offset+4], extLenWords)
			offset += 4
			copy(data[offset:], p.Header.HeaderExtension.Header)
			offset += len(p.Header.HeaderExtension.Header)
		}
	}

	// 负载
	if len(p.Payload) > 0 {
		copy(data[offset:], p.Payload)
	}

	return data
}

// boolToByte 将布尔值转换为字节（0 或 1）
func boolToByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}
