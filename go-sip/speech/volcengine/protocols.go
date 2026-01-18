package volcengine

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"

	"github.com/gorilla/websocket"
)

type (
	EventType           int32
	MsgType             uint8
	MsgTypeFlagBits     uint8
	VersionBits         uint8
	HeaderSizeBits      uint8
	SerializationBits   uint8
	CompressionBits     uint8
)

const (
	MsgTypeFlagNoSeq       MsgTypeFlagBits = 0
	MsgTypeFlagPositiveSeq MsgTypeFlagBits = 0b1
	MsgTypeFlagLastNoSeq   MsgTypeFlagBits = 0b10
	MsgTypeFlagNegativeSeq MsgTypeFlagBits = 0b11
	MsgTypeFlagWithEvent   MsgTypeFlagBits = 0b100
)

const (
	Version1 VersionBits = iota + 1
)

const (
	HeaderSize4 HeaderSizeBits = iota + 1
)

const (
	SerializationJSON SerializationBits = 0b1
)

const (
	CompressionNone CompressionBits = 0
	CompressionGzip CompressionBits = 1
)

const (
	MsgTypeFullClientRequest    MsgType = 0b1
	MsgTypeAudioOnlyClient      MsgType = 0b10
	MsgTypeFullServerResponse   MsgType = 0b1001
	MsgTypeAudioOnlyServer      MsgType = 0b1011
	MsgTypeFrontEndResultServer MsgType = 0b1100
	MsgTypeError                MsgType = 0b1111
)

const (
	EventType_None               EventType = 0
	EventType_StartConnection    EventType = 1
	EventType_FinishConnection   EventType = 2
	EventType_ConnectionStarted  EventType = 50
	EventType_ConnectionFailed   EventType = 51
	EventType_ConnectionFinished EventType = 52
	EventType_StartSession       EventType = 100
	EventType_FinishSession      EventType = 102
	EventType_SessionStarted     EventType = 150
	EventType_SessionFinished    EventType = 152
	EventType_SessionFailed      EventType = 153
	EventType_TaskRequest        EventType = 200
	EventType_TTSResponse        EventType = 352
	EventType_TTSEnded           EventType = 359
	EventType_ASRResponse        EventType = 451
	EventType_ASREnded           EventType = 459
)

type Message struct {
	Version       VersionBits
	HeaderSize    HeaderSizeBits
	MsgType       MsgType
	MsgTypeFlag   MsgTypeFlagBits
	Serialization SerializationBits
	Compression   CompressionBits
	EventType     EventType
	SessionID     string
	ConnectID     string
	Sequence      int32
	ErrorCode     uint32
	Payload       []byte
}

func NewMessage(msgType MsgType, flag MsgTypeFlagBits) (*Message, error) {
	return &Message{
		MsgType:       msgType,
		MsgTypeFlag:   flag,
		Version:       Version1,
		HeaderSize:    HeaderSize4,
		Serialization: SerializationJSON,
		Compression:   CompressionNone,
	}, nil
}

// CreateAudioOnlyMessage 创建音频消息
func CreateAudioOnlyMessage(audioData []byte, flag MsgTypeFlagBits, sequence int32) []byte {
	// 压缩音频数据
	compressedAudio, err := CompressPayload(audioData, CompressionGzip)
	if err != nil {
		// 如果压缩失败，使用原始数据
		compressedAudio = audioData
	}
	
	msg := &Message{
		MsgType:       MsgTypeAudioOnlyClient,
		MsgTypeFlag:   flag,
		Version:       Version1,
		HeaderSize:    HeaderSize4,
		Serialization: SerializationJSON,
		Compression:   CompressionGzip,
		Sequence:      sequence,
		Payload:       compressedAudio,
	}
	
	data, _ := msg.Marshal()
	return data
}

// ParseMessage 解析消息
func ParseMessage(data []byte) (*Message, error) {
	buf := bytes.NewBuffer(data)
	
	// 读取头部
	versionAndHeaderSize, err := buf.ReadByte()
	if err != nil {
		return nil, err
	}
	
	version := VersionBits(versionAndHeaderSize >> 4)
	headerSize := HeaderSizeBits(versionAndHeaderSize & 0b00001111)
	
	msgTypeAndFlag, err := buf.ReadByte()
	if err != nil {
		return nil, err
	}
	
	msgType := MsgType(msgTypeAndFlag >> 4)
	msgTypeFlag := MsgTypeFlagBits(msgTypeAndFlag & 0b00001111)
	
	serializationCompression, err := buf.ReadByte()
	if err != nil {
		return nil, err
	}
	
	serialization := SerializationBits(serializationCompression >> 4)
	compression := CompressionBits(serializationCompression & 0b00001111)
	
	// 跳过头部填充
	headerSizeBytes := 4 * int(headerSize)
	readSize := 3
	if paddingSize := headerSizeBytes - readSize; paddingSize > 0 {
		buf.Next(paddingSize)
	}
	
	msg := &Message{
		Version:       version,
		HeaderSize:    headerSize,
		MsgType:       msgType,
		MsgTypeFlag:   msgTypeFlag,
		Serialization: serialization,
		Compression:   compression,
	}
	
	// 读取事件类型（如果有）
	if msgTypeFlag == MsgTypeFlagWithEvent {
		var eventType EventType
		if err := binary.Read(buf, binary.BigEndian, &eventType); err != nil {
			return nil, err
		}
		msg.EventType = eventType
		
		// 读取 SessionID（如果需要）
		if eventType != EventType_StartConnection && eventType != EventType_FinishConnection &&
			eventType != EventType_ConnectionStarted && eventType != EventType_ConnectionFailed {
			var sessionIDSize uint32
			if err := binary.Read(buf, binary.BigEndian, &sessionIDSize); err != nil {
				return nil, err
			}
			sessionIDBytes := make([]byte, sessionIDSize)
			if _, err := buf.Read(sessionIDBytes); err != nil {
				return nil, err
			}
			msg.SessionID = string(sessionIDBytes)
		}
	}
	
	// 读取序列号（如果有）
	if msgTypeFlag == MsgTypeFlagPositiveSeq || msgTypeFlag == MsgTypeFlagNegativeSeq {
		var sequence int32
		if err := binary.Read(buf, binary.BigEndian, &sequence); err != nil {
			return nil, err
		}
		msg.Sequence = sequence
	}
	
	// 读取错误码（如果是错误消息）
	if msgType == MsgTypeError {
		var errorCode uint32
		if err := binary.Read(buf, binary.BigEndian, &errorCode); err != nil {
			return nil, err
		}
		msg.ErrorCode = errorCode
	}
	
	// 读取 Payload
	var payloadSize uint32
	if err := binary.Read(buf, binary.BigEndian, &payloadSize); err != nil {
		return nil, err
	}
	
	payload := make([]byte, payloadSize)
	if _, err := buf.Read(payload); err != nil {
		return nil, err
	}
	msg.Payload = payload
	
	return msg, nil
}

func (m *Message) Marshal() ([]byte, error) {
	buf := new(bytes.Buffer)

	// 构建 header（固定4字节）
	header := []uint8{
		uint8(m.Version)<<4 | uint8(m.HeaderSize),
		uint8(m.MsgType)<<4 | uint8(m.MsgTypeFlag),
		uint8(m.Serialization)<<4 | uint8(m.Compression),
		0x00, // reserved byte
	}

	if err := binary.Write(buf, binary.BigEndian, header); err != nil {
		return nil, err
	}

	writers, err := m.writers()
	if err != nil {
		return nil, err
	}

	for _, write := range writers {
		if err := write(buf); err != nil {
			return nil, err
		}
	}

	return buf.Bytes(), nil
}

// CompressPayload 压缩 payload
func CompressPayload(data []byte, compression CompressionBits) ([]byte, error) {
	if compression == CompressionNone {
		return data, nil
	}
	
	if compression == CompressionGzip {
		var buf bytes.Buffer
		gzipWriter := gzip.NewWriter(&buf)
		if _, err := gzipWriter.Write(data); err != nil {
			return nil, err
		}
		if err := gzipWriter.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	
	return nil, fmt.Errorf("unsupported compression: %d", compression)
}

// DecompressPayload 解压 payload
func DecompressPayload(data []byte, compression CompressionBits) ([]byte, error) {
	if compression == CompressionNone {
		return data, nil
	}
	
	if compression == CompressionGzip {
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer reader.Close()
		
		return io.ReadAll(reader)
	}
	
	return nil, fmt.Errorf("unsupported compression: %d", compression)
}

func (m *Message) Unmarshal(data []byte) error {
	buf := bytes.NewBuffer(data)

	versionAndHeaderSize, err := buf.ReadByte()
	if err != nil {
		return err
	}

	m.Version = VersionBits(versionAndHeaderSize >> 4)
	m.HeaderSize = HeaderSizeBits(versionAndHeaderSize & 0b00001111)

	_, err = buf.ReadByte()
	if err != nil {
		return err
	}

	serializationCompression, err := buf.ReadByte()
	if err != nil {
		return err
	}

	m.Serialization = SerializationBits(serializationCompression & 0b11110000)
	m.Compression = CompressionBits(serializationCompression & 0b00001111)

	headerSize := 4 * int(m.HeaderSize)
	readSize := 3
	if paddingSize := headerSize - readSize; paddingSize > 0 {
		if n, err := buf.Read(make([]byte, paddingSize)); err != nil || n < paddingSize {
			return fmt.Errorf("insufficient header bytes: expected %d, got %d", paddingSize, n)
		}
	}

	readers, err := m.readers()
	if err != nil {
		return err
	}

	for _, read := range readers {
		if err := read(buf); err != nil {
			return err
		}
	}

	return nil
}

func (m *Message) writers() (writers []func(*bytes.Buffer) error, _ error) {
	if m.MsgTypeFlag == MsgTypeFlagWithEvent {
		writers = append(writers, m.writeEvent, m.writeSessionID)
	}

	switch m.MsgType {
	case MsgTypeFullClientRequest, MsgTypeFullServerResponse, MsgTypeFrontEndResultServer, MsgTypeAudioOnlyClient, MsgTypeAudioOnlyServer:
		if m.MsgTypeFlag == MsgTypeFlagPositiveSeq || m.MsgTypeFlag == MsgTypeFlagNegativeSeq {
			writers = append(writers, m.writeSequence)
		}
	case MsgTypeError:
		writers = append(writers, m.writeErrorCode)
	default:
		return nil, fmt.Errorf("unsupported message type: %d", m.MsgType)
	}

	writers = append(writers, m.writePayload)
	return writers, nil
}

func (m *Message) writeEvent(buf *bytes.Buffer) error {
	return binary.Write(buf, binary.BigEndian, m.EventType)
}

func (m *Message) writeSessionID(buf *bytes.Buffer) error {
	switch m.EventType {
	case EventType_StartConnection, EventType_FinishConnection,
		EventType_ConnectionStarted, EventType_ConnectionFailed:
		return nil
	}

	size := len(m.SessionID)
	if size > math.MaxUint32 {
		return fmt.Errorf("session ID size (%d) exceeds max(uint32)", size)
	}

	if err := binary.Write(buf, binary.BigEndian, uint32(size)); err != nil {
		return err
	}

	buf.WriteString(m.SessionID)
	return nil
}

func (m *Message) writeSequence(buf *bytes.Buffer) error {
	return binary.Write(buf, binary.BigEndian, m.Sequence)
}

func (m *Message) writeErrorCode(buf *bytes.Buffer) error {
	return binary.Write(buf, binary.BigEndian, m.ErrorCode)
}

func (m *Message) writePayload(buf *bytes.Buffer) error {
	size := len(m.Payload)
	if size > math.MaxUint32 {
		return fmt.Errorf("payload size (%d) exceeds max(uint32)", size)
	}

	if err := binary.Write(buf, binary.BigEndian, uint32(size)); err != nil {
		return err
	}

	buf.Write(m.Payload)
	return nil
}

func (m *Message) readers() (readers []func(*bytes.Buffer) error, _ error) {
	switch m.MsgType {
	case MsgTypeFullClientRequest, MsgTypeFullServerResponse, MsgTypeFrontEndResultServer, MsgTypeAudioOnlyClient, MsgTypeAudioOnlyServer:
		if m.MsgTypeFlag == MsgTypeFlagPositiveSeq || m.MsgTypeFlag == MsgTypeFlagNegativeSeq {
			readers = append(readers, m.readSequence)
		}
	case MsgTypeError:
		readers = append(readers, m.readErrorCode)
	default:
		return nil, fmt.Errorf("unsupported message type: %d", m.MsgType)
	}

	if m.MsgTypeFlag == MsgTypeFlagWithEvent {
		readers = append(readers, m.readEvent, m.readSessionID, m.readConnectID)
	}

	readers = append(readers, m.readPayload)
	return readers, nil
}

func (m *Message) readEvent(buf *bytes.Buffer) error {
	return binary.Read(buf, binary.BigEndian, &m.EventType)
}

func (m *Message) readSessionID(buf *bytes.Buffer) error {
	switch m.EventType {
	case EventType_StartConnection, EventType_FinishConnection,
		EventType_ConnectionStarted, EventType_ConnectionFailed,
		EventType_ConnectionFinished:
		return nil
	}

	var size uint32
	if err := binary.Read(buf, binary.BigEndian, &size); err != nil {
		return err
	}

	if size > 0 {
		m.SessionID = string(buf.Next(int(size)))
	}

	return nil
}

func (m *Message) readConnectID(buf *bytes.Buffer) error {
	switch m.EventType {
	case EventType_ConnectionStarted, EventType_ConnectionFailed,
		EventType_ConnectionFinished:
	default:
		return nil
	}

	var size uint32
	if err := binary.Read(buf, binary.BigEndian, &size); err != nil {
		return err
	}

	if size > 0 {
		m.ConnectID = string(buf.Next(int(size)))
	}

	return nil
}

func (m *Message) readSequence(buf *bytes.Buffer) error {
	return binary.Read(buf, binary.BigEndian, &m.Sequence)
}

func (m *Message) readErrorCode(buf *bytes.Buffer) error {
	return binary.Read(buf, binary.BigEndian, &m.ErrorCode)
}

func (m *Message) readPayload(buf *bytes.Buffer) error {
	var size uint32
	if err := binary.Read(buf, binary.BigEndian, &size); err != nil {
		return err
	}

	if size > 0 {
		m.Payload = buf.Next(int(size))
	}

	return nil
}

func NewMessageFromBytes(data []byte) (*Message, error) {
	if len(data) < 3 {
		return nil, fmt.Errorf("data too short: expected at least 3 bytes, got %d", len(data))
	}

	typeAndFlag := data[1]
	msg, err := NewMessage(MsgType(typeAndFlag>>4), MsgTypeFlagBits(typeAndFlag&0b00001111))
	if err != nil {
		return nil, err
	}

	if err := msg.Unmarshal(data); err != nil {
		return nil, err
	}

	return msg, nil
}

func ReceiveMessage(conn *websocket.Conn) (*Message, error) {
	mt, frame, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	if mt != websocket.BinaryMessage && mt != websocket.TextMessage {
		return nil, fmt.Errorf("unexpected Websocket message type: %d", mt)
	}
	return NewMessageFromBytes(frame)
}

func WaitForEvent(conn *websocket.Conn, msgType MsgType, eventType EventType) (*Message, error) {
	log.Printf("⏳ 等待事件: MsgType=%d, EventType=%d", msgType, eventType)
	for {
		msg, err := ReceiveMessage(conn)
		if err != nil {
			log.Printf("❌ 接收消息失败: %v", err)
			return nil, err
		}
		log.Printf("📨 收到消息: MsgType=%d, EventType=%d, PayloadSize=%d", 
			msg.MsgType, msg.EventType, len(msg.Payload))
		
		if msg.MsgType == msgType && msg.EventType == eventType {
			log.Printf("✓ 收到期望的事件")
			return msg, nil
		}
		if msg.MsgType == MsgTypeError {
			log.Printf("❌ 收到错误消息: code=%d, payload=%s", msg.ErrorCode, string(msg.Payload))
			return nil, fmt.Errorf("error message: code=%d, payload=%s", msg.ErrorCode, string(msg.Payload))
		}
		log.Printf("⚠️  收到其他消息，继续等待...")
	}
}

func StartConnection(conn *websocket.Conn) error {
	msg, err := NewMessage(MsgTypeFullClientRequest, MsgTypeFlagWithEvent)
	if err != nil {
		return err
	}
	msg.EventType = EventType_StartConnection
	msg.Payload = []byte("{}")
	frame, err := msg.Marshal()
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, frame)
}

func FinishConnection(conn *websocket.Conn) error {
	msg, err := NewMessage(MsgTypeFullClientRequest, MsgTypeFlagWithEvent)
	if err != nil {
		return err
	}
	msg.EventType = EventType_FinishConnection
	msg.Payload = []byte("{}")
	frame, err := msg.Marshal()
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, frame)
}

func StartSession(conn *websocket.Conn, payload []byte, sessionID string) error {
	msg, err := NewMessage(MsgTypeFullClientRequest, MsgTypeFlagWithEvent)
	if err != nil {
		return err
	}
	msg.EventType = EventType_StartSession
	msg.SessionID = sessionID
	msg.Payload = payload
	frame, err := msg.Marshal()
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, frame)
}

func FinishSession(conn *websocket.Conn, sessionID string) error {
	msg, err := NewMessage(MsgTypeFullClientRequest, MsgTypeFlagWithEvent)
	if err != nil {
		return err
	}
	msg.EventType = EventType_FinishSession
	msg.SessionID = sessionID
	msg.Payload = []byte("{}")
	frame, err := msg.Marshal()
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, frame)
}

func TaskRequest(conn *websocket.Conn, payload []byte, sessionID string) error {
	msg, err := NewMessage(MsgTypeFullClientRequest, MsgTypeFlagWithEvent)
	if err != nil {
		return err
	}
	msg.EventType = EventType_TaskRequest
	msg.SessionID = sessionID
	msg.Payload = payload
	frame, err := msg.Marshal()
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, frame)
}

func AudioOnlyClient(conn *websocket.Conn, payload []byte, flag MsgTypeFlagBits, sequence int32) error {
	msg, err := NewMessage(MsgTypeAudioOnlyClient, flag)
	if err != nil {
		return err
	}
	msg.Sequence = sequence
	msg.Payload = payload
	frame, err := msg.Marshal()
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, frame)
}
