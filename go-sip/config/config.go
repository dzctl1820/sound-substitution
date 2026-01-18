package config

import "time"

// Config 保存服务器配置
type Config struct {
	// SIP 配置
	SIPPort       int    `json:"sip_port"`
	SIPDomain     string `json:"sip_domain"`
	SIPUser       string `json:"sip_user"`

	// RTP 配置
	RTPPortStart  int    `json:"rtp_port_start"`
	RTPPortEnd    int    `json:"rtp_port_end"`

	// 编解码器配置
	OpusSampleRate int     `json:"opus_sample_rate"`
	OpusChannels   int     `json:"opus_channels"`
	OpusFrameSize  int     `json:"opus_frame_size"`

	// 会话配置
	SessionTimeout time.Duration `json:"session_timeout"`
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	return &Config{
		SIPPort:        5060,
		SIPDomain:      "localhost",
		SIPUser:        "server",
		RTPPortStart:   10000,
		RTPPortEnd:     20000,
		OpusSampleRate: 48000,
		OpusChannels:   2,
		OpusFrameSize:  960, // 48kHz 下 20ms
		SessionTimeout: 5 * time.Minute,
	}
}
