package sip

import (
	"bufio"
	"fmt"
	"net/url"
	"strings"
)

// Message 表示 SIP 消息
type Message struct {
	Method       string
	RequestURI   string // 用于请求
	StatusCode   int    // 用于响应
	ReasonPhrase string // 用于响应
	Headers      map[string]string
	Body         string
	RequestLine  string // 原始请求/响应行
}

// ParseMessage 解析 SIP 消息字符串
func ParseMessage(data string) (*Message, error) {
	// 忽略 SIP 保活数据包 (CRLF CRLF)
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return nil, fmt.Errorf("保活数据包")
	}
	
	msg := &Message{
		Headers: make(map[string]string),
	}

	scanner := bufio.NewScanner(strings.NewReader(data))
	if !scanner.Scan() {
		return nil, fmt.Errorf("空 SIP 消息")
	}

	// 解析请求行或状态行
	firstLine := scanner.Text()
	msg.RequestLine = firstLine

	if strings.HasPrefix(firstLine, "SIP/2.0") {
		// 响应
		parts := strings.SplitN(firstLine, " ", 3)
		if len(parts) < 3 {
			return nil, fmt.Errorf("无效的 SIP 响应行: %s", firstLine)
		}
		msg.StatusCode = parseStatusCode(parts[1])
		msg.ReasonPhrase = parts[2]
	} else {
		// 请求
		parts := strings.SplitN(firstLine, " ", 3)
		if len(parts) < 3 {
			return nil, fmt.Errorf("无效的 SIP 请求行: %s", firstLine)
		}
		msg.Method = parts[0]
		msg.RequestURI = parts[1]
	}

	// 解析头
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			// 空行表示头结束
			break
		}

		// 处理头延续
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			// 这是延续行 (为简单起见不处理)
			continue
		}

		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			msg.Headers[strings.ToUpper(key)] = value
		}
	}

	// 解析正文
	if scanner.Scan() {
		var body strings.Builder
		body.WriteString(scanner.Text())
		for scanner.Scan() {
			body.WriteString("\n")
			body.WriteString(scanner.Text())
		}
		msg.Body = body.String()
	}

	return msg, nil
}

// parseStatusCode 将状态码字符串解析为 int
func parseStatusCode(s string) int {
	var code int
	fmt.Sscanf(s, "%d", &code)
	return code
}

// GetHeader 通过键返回头值
func (m *Message) GetHeader(key string) string {
	return m.Headers[strings.ToUpper(key)]
}

// GetCallID 返回 Call-ID 头
func (m *Message) GetCallID() string {
	return m.GetHeader("Call-ID")
}

// GetFrom 返回 From 头
func (m *Message) GetFrom() string {
	return m.GetHeader("From")
}

// GetTo 返回 To 头
func (m *Message) GetTo() string {
	return m.GetHeader("To")
}

// GetFromTag 从 From 头返回标签
func (m *Message) GetFromTag() string {
	return extractTag(m.GetFrom())
}

// GetToTag 从 To 头返回标签
func (m *Message) GetToTag() string {
	return extractTag(m.GetTo())
}

// GetCSeq 返回 CSeq 头组件
func (m *Message) GetCSeq() (uint64, string) {
	cseq := m.GetHeader("CSeq")
	parts := strings.SplitN(cseq, " ", 2)
	if len(parts) != 2 {
		return 0, ""
	}
	var seq uint64
	fmt.Sscanf(parts[0], "%d", &seq)
	return seq, parts[1]
}

// GetContentType 返回 Content-Type 头
func (m *Message) GetContentType() string {
	return m.GetHeader("Content-Type")
}

// ExtractTag 从头值提取标签参数
func extractTag(value string) string {
	// 在头中查找 tag=
	idx := strings.Index(value, "tag=")
	if idx == -1 {
		idx = strings.Index(value, "Tag=")
		if idx == -1 {
			return ""
		}
	}

	tag := value[idx+4:]
	// 处理引号
	if strings.HasPrefix(tag, "\"") {
		end := strings.Index(tag[1:], "\"")
		if end == -1 {
			return tag
		}
		return tag[1 : end+1]
	}

	// 查找结尾或分隔符
	if idx := strings.IndexAny(tag, ";>"); idx != -1 {
		return tag[:idx]
	}

	return tag
}

// NewRequest 创建新的 SIP 请求
func NewRequest(method, requestURI, from, to, callID, cseq, body string) *Message {
	msg := &Message{
		Method:      method,
		RequestURI:  requestURI,
		Headers:     make(map[string]string),
		Body:        body,
		RequestLine: fmt.Sprintf("%s %s SIP/2.0", method, requestURI),
	}

	msg.Headers["From"] = from
	msg.Headers["To"] = to
	msg.Headers["Call-ID"] = callID
	msg.Headers["CSeq"] = cseq
	msg.Headers["Via"] = "SIP/2.0/UDP localhost:5060;branch=z9hG4bK0"
	msg.Headers["Contact"] = "<sip:server@localhost:5060>"
	msg.Headers["Max-Forwards"] = "70"
	msg.Headers["User-Agent"] = "Go-SIP-Server/1.0"
	msg.Headers["Allow"] = "INVITE, ACK, CANCEL, BYE, REGISTER, OPTIONS"

	if body != "" {
		msg.Headers["Content-Type"] = "application/sdp"
		msg.Headers["Content-Length"] = fmt.Sprintf("%d", len(body))
	} else {
		msg.Headers["Content-Length"] = "0"
	}

	return msg
}

// NewResponse 创建新的 SIP 响应
func NewResponse(statusCode int, reasonPhrase string, request *Message, body string) *Message {
	msg := &Message{
		StatusCode:   statusCode,
		ReasonPhrase: reasonPhrase,
		Headers:      make(map[string]string),
		Body:         body,
		RequestLine:  fmt.Sprintf("SIP/2.0 %d %s", statusCode, reasonPhrase),
	}

	// 复制相关头
	if via := request.GetHeader("Via"); via != "" {
		msg.Headers["Via"] = via
	}
	if from := request.GetFrom(); from != "" {
		msg.Headers["From"] = from
	}
	if to := request.GetTo(); to != "" {
		msg.Headers["To"] = to
	}
	if callID := request.GetCallID(); callID != "" {
		msg.Headers["Call-ID"] = callID
	}
	if cseq := request.GetHeader("CSeq"); cseq != "" {
		msg.Headers["CSeq"] = cseq
	}
	msg.Headers["Contact"] = "<sip:server@localhost:5060>"
	msg.Headers["User-Agent"] = "Go-SIP-Server/1.0"

	if body != "" {
		msg.Headers["Content-Type"] = "application/sdp"
		msg.Headers["Content-Length"] = fmt.Sprintf("%d", len(body))
	} else {
		msg.Headers["Content-Length"] = "0"
	}

	return msg
}

// String 返回消息的字符串表示
func (m *Message) String() string {
	var sb strings.Builder

	if m.StatusCode > 0 {
		sb.WriteString(fmt.Sprintf("SIP/2.0 %d %s\r\n", m.StatusCode, m.ReasonPhrase))
	} else {
		sb.WriteString(fmt.Sprintf("%s %s SIP/2.0\r\n", m.Method, m.RequestURI))
	}

	// 写入头
	for key, value := range m.Headers {
		sb.WriteString(fmt.Sprintf("%s: %s\r\n", key, value))
	}

	sb.WriteString("\r\n")

	// 写入正文
	if m.Body != "" {
		sb.WriteString(m.Body)
	}

	return sb.String()
}

// ParseURI 解析 SIP URI
func ParseURI(uri string) (*url.URL, error) {
	// 如果存在，移除 sip: 前缀
	if strings.HasPrefix(uri, "sip:") {
		uri = "sip://" + uri[4:]
	} else if !strings.HasPrefix(uri, "sip://") {
		uri = "sip://" + uri
	}

	return url.Parse(uri)
}
