package sip

import (
	"fmt"
	"net"
	"strings"
)

// DialogState 表示 SIP 对话的状态
type DialogState int

const (
	DialogNew DialogState = iota
	DialogEarly
	DialogConfirmed
	DialogEstablished
	DialogTerminated
)

func (s DialogState) String() string {
	switch s {
	case DialogNew:
		return "New"
	case DialogEarly:
		return "Early"
	case DialogConfirmed:
		return "Confirmed"
	case DialogEstablished:
		return "Established"
	case DialogTerminated:
		return "Terminated"
	default:
		return "Unknown"
	}
}

// Dialog 表示 SIP 对话
type Dialog struct {
	CallID       string
	LocalTag     string
	RemoteTag    string
	LocalURI     string
	RemoteURI    string
	State        DialogState
	RemoteAddr   *net.UDPAddr
	RemoteFrom   string
	RemoteTo     string
	RemoteContact string
	LocalSDP     *SDP
	RemoteSDP    *SDP
	RemoteRTPAddr string
	RemoteRTPPort int
	LocalRTPAddr  string
	LocalRTPPort   int
	
	// RTP 会话
	RTPSender RTPSender
	RTPSession interface{} // 存储完整的 RTP session 以便关闭
	
	// 音频录制器
	AudioRecorder interface{} // 存储音频录制器
	
	// 静音包发送器控制
	SilenceSenderStop chan struct{} // 停止静音包发送器的通道
	SilenceSenderPause chan bool    // 暂停/恢复静音包发送器的通道
}

// RTPSender 用于发送 RTP 数据包的接口
type RTPSender interface {
	Send(packet interface{}) error
}

// RTPSessionCloser 用于关闭 RTP 会话的接口
type RTPSessionCloser interface {
	Stop()
}

// NewDialog 创建新的对话
func NewDialog(callID, from, to, contact string) *Dialog {
	return &Dialog{
		CallID:        callID,
		RemoteFrom:    from,
		RemoteTo:      to,
		RemoteContact: contact,
		State:         DialogNew,
	}
}

// GetLocalTag 返回本地标签
func (d *Dialog) GetLocalTag() string {
	return d.LocalTag
}

// GetRemoteTag 返回远程标签
func (d *Dialog) GetRemoteTag() string {
	return d.RemoteTag
}

// SetLocalTag 设置本地标签
func (d *Dialog) SetLocalTag(tag string) {
	d.LocalTag = tag
}

// SetRemoteTag 设置远程标签
func (d *Dialog) SetRemoteTag(tag string) {
	d.RemoteTag = tag
}

// IsEstablished 如果对话已建立则返回 true
func (d *Dialog) IsEstablished() bool {
	return d.State == DialogEstablished
}

// GetRemoteRTPAddress 返回远程 RTP 地址
func (d *Dialog) GetRemoteRTPAddress() (string, int) {
	return d.RemoteRTPAddr, d.RemoteRTPPort
}

// GetLocalRTPAddress 返回本地 RTP 地址
func (d *Dialog) GetLocalRTPAddress() (string, int) {
	return d.LocalRTPAddr, d.LocalRTPPort
}

// SDP 表示会话描述协议消息
type SDP struct {
	Version      int
	Username     string
	SessionID    string
	SessionVersion string
	Connection   *SDPConnection
	Time         *SDPTime
	Attributes   []*SDPAttribute
	Media        []*SDPMedia
}

// SDPConnection 表示连接信息
type SDPConnection struct {
	NetType string
	AddrType string
	Address string
}

// SDPTime 表示时间描述
type SDPTime struct {
	StartTime string
	StopTime  string
}

// SDPAttribute 表示 SDP 属性
type SDPAttribute struct {
	Name  string
	Value string
}

// SDPMedia 表示媒体描述
type SDPMedia struct {
	Type     string
	Port     int
	Protocol string
	Codecs   []string
	Attributes []*SDPAttribute
	Codec    string // 选定的编解码器
	Format   string // 选定的格式
}

// ParseSDP 解析 SDP 字符串
func ParseSDP(sdpStr string) (*SDP, error) {
	sdp := &SDP{
		Version: -1,
		Media:   make([]*SDPMedia, 0),
	}

	lines := splitLines(sdpStr)
	var currentMedia *SDPMedia

	for _, line := range lines {
		if len(line) < 2 || line[1] != '=' {
			continue
		}

		fieldType := line[0]
		value := line[2:]

		switch fieldType {
		case 'v':
			fmt.Sscanf(value, "%d", &sdp.Version)
		case 'o':
			parts := splitWhitespace(value)
			if len(parts) >= 6 {
				sdp.Username = parts[0]
				sdp.SessionID = parts[1]
				sdp.SessionVersion = parts[2]
			}
		case 's':
			// 会话名称，暂时跳过
		case 'c':
			conn := parseConnection(value)
			if conn != nil {
				sdp.Connection = conn
			}
		case 't':
			timeInfo := parseTime(value)
			if timeInfo != nil {
				sdp.Time = timeInfo
			}
		case 'm':
			if currentMedia != nil {
				sdp.Media = append(sdp.Media, currentMedia)
			}
			currentMedia = parseMedia(value)
		case 'a':
			attr := parseAttribute(value)
			if currentMedia != nil {
				currentMedia.Attributes = append(currentMedia.Attributes, attr)
				// 解析编解码器信息 - 从 rtpmap 属性构建编解码器映射
				if attr.Name == "rtpmap" {
					parts := splitWhitespace(attr.Value)
					if len(parts) >= 2 {
						payloadType := parts[0]
						codecInfo := parts[1]
						// 存储在属性中以便后续匹配
						attr := &SDPAttribute{
							Name:  "rtpmap:" + payloadType,
							Value: codecInfo,
						}
						currentMedia.Attributes = append(currentMedia.Attributes, attr)
					}
				}
			} else {
				sdp.Attributes = append(sdp.Attributes, attr)
			}
		}
	}

	if currentMedia != nil {
		sdp.Media = append(sdp.Media, currentMedia)
	}

	return sdp, nil
}

// GenerateSDP 生成 SDP 提议/应答
func GenerateSDP(port int, username, domain string) *SDP {
	return GenerateSDPWithProtocol(port, username, domain, "RTP/AVP")
}

// GenerateSDPWithProtocol 使用指定协议生成 SDP 提议/应答
func GenerateSDPWithProtocol(port int, username, domain, protocol string) *SDP {
	rtpPort := port + 10000 // RTP 端口
	
	// 生成纯数字的 session-id（使用时间戳，符合 RFC 4566 规范）
	// 使用当前时间的 Unix 时间戳作为 session-id
	sessionID := fmt.Sprintf("%d", 1234567890) // 使用固定值以保持会话一致性
	sessionVersion := fmt.Sprintf("%d", 1234567890)
	
	// 简化 SDP 属性，只保留基础的 rtpmap
	// 删除 a=rtcp 行，让客户端使用默认逻辑（RTP端口+1）
	attributes := []*SDPAttribute{
		{Name: "rtpmap", Value: "0 PCMU/8000"},
		{Name: "rtpmap", Value: "8 PCMA/8000"},
	}
	
	media := &SDPMedia{
		Type:       "audio",
		Port:       rtpPort,
		Protocol:   protocol,
		Codecs:     []string{"0", "8"}, // PCMU (0), PCMA (8)
		Attributes: attributes,
		Codec:      "PCMU",
		Format:     "0",
	}

	return &SDP{
		Version:        0,
		Username:       username,
		SessionID:      sessionID,
		SessionVersion: sessionVersion,
		Connection: &SDPConnection{
			NetType:  "IN",
			AddrType: "IP4",
			Address:  domain,
		},
		Time: &SDPTime{
			StartTime: "0",
			StopTime:  "0",
		},
		Media: []*SDPMedia{media},
	}
}

// generateSimpleCryptoKey 生成简单的 SRTP 加密密钥（Base64 编码）
// 注意：这是简化版本，生产环境应使用 crypto/rand 生成真正的随机密钥
func generateSimpleCryptoKey() string {
	// AES_CM_128_HMAC_SHA1_80 需要 30 字节的密钥材料
	// 这里使用固定值作为演示（实际应该每次生成随机值）
	key := []byte{
		0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC, 0xDE, 0xF0,
		0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88,
		0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF, 0x00, 0x11,
		0x22, 0x33, 0x44, 0x55, 0x66, 0x77,
	}
	// Base64 编码
	encoded := make([]byte, 40) // Base64 编码后约 40 字节
	base64Encode(key, encoded)
	return string(encoded)
}

// base64Encode 简单的 Base64 编码实现
func base64Encode(src, dst []byte) {
	const base64Table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	
	di := 0
	for si := 0; si < len(src); si += 3 {
		val := uint32(src[si]) << 16
		if si+1 < len(src) {
			val |= uint32(src[si+1]) << 8
		}
		if si+2 < len(src) {
			val |= uint32(src[si+2])
		}
		
		dst[di] = base64Table[(val>>18)&0x3F]
		dst[di+1] = base64Table[(val>>12)&0x3F]
		dst[di+2] = base64Table[(val>>6)&0x3F]
		dst[di+3] = base64Table[val&0x3F]
		di += 4
	}
}

// String 返回 SDP 的字符串表示
func (sdp *SDP) String() string {
	var builder strings.Builder

	builder.WriteString(fmt.Sprintf("v=%d\r\n", sdp.Version))
	builder.WriteString(fmt.Sprintf("o=%s %s %s IN IP4 %s\r\n", sdp.Username, sdp.SessionID, sdp.SessionVersion, sdp.Connection.Address))
	builder.WriteString("s=-\r\n")
	builder.WriteString(fmt.Sprintf("c=IN IP4 %s\r\n", sdp.Connection.Address))
	builder.WriteString(fmt.Sprintf("t=%s %s\r\n", sdp.Time.StartTime, sdp.Time.StopTime))

	for _, media := range sdp.Media {
		codecsStr := strings.Join(media.Codecs, " ")
		builder.WriteString(fmt.Sprintf("m=%s %d %s %s\r\n", media.Type, media.Port, media.Protocol, codecsStr))

		// 添加属性
		for _, attr := range media.Attributes {
			if attr.Value != "" {
				builder.WriteString(fmt.Sprintf("a=%s:%s\r\n", attr.Name, attr.Value))
			} else {
				builder.WriteString(fmt.Sprintf("a=%s\r\n", attr.Name))
			}
		}
	}

	return builder.String()
}

// parseConnection 解析 SDP 连接字段
func parseConnection(value string) *SDPConnection {
	parts := splitWhitespace(value)
	if len(parts) >= 3 {
		return &SDPConnection{
			NetType:  parts[0],
			AddrType: parts[1],
			Address:  parts[2],
		}
	}
	return nil
}

// parseTime 解析 SDP 时间字段
func parseTime(value string) *SDPTime {
	parts := splitWhitespace(value)
	if len(parts) >= 2 {
		return &SDPTime{
			StartTime: parts[0],
			StopTime:  parts[1],
		}
	}
	return nil
}

// parseMedia 解析 SDP 媒体字段
func parseMedia(value string) *SDPMedia {
	parts := splitWhitespace(value)
	if len(parts) < 4 {
		return nil
	}

	var port int
	fmt.Sscanf(parts[1], "%d", &port)

	media := &SDPMedia{
		Type:     parts[0],
		Port:     port,
		Protocol: parts[2],
		Codecs:   parts[3:],
	}

	return media
}

// parseAttribute 解析 SDP 属性字段
func parseAttribute(value string) *SDPAttribute {
	if idx := strings.Index(value, ":"); idx != -1 {
		return &SDPAttribute{
			Name:  value[:idx],
			Value: value[idx+1:],
		}
	}
	return &SDPAttribute{
		Name:  value,
		Value: "",
	}
}

// splitLines 将字符串分割为行
func splitLines(s string) []string {
	var lines []string
	start := 0
	for i, c := range s {
		if c == '\r' || c == '\n' {
			if i > start {
				lines = append(lines, s[start:i])
			}
			// 跳过 \r\n 序列
			if c == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// splitWhitespace 按空白字符分割字符串
func splitWhitespace(s string) []string {
	var parts []string
	start := -1
	for i, c := range s {
		if c == ' ' || c == '\t' {
			if start != -1 {
				parts = append(parts, s[start:i])
				start = -1
			}
		} else {
			if start == -1 {
				start = i
			}
		}
	}
	if start != -1 {
		parts = append(parts, s[start:])
	}
	return parts
}
