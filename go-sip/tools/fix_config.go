package main

import (
	"fmt"
	"os"
)

func main() {
	content := `package config

import (
	"bufio"
	"log"
	"os"
	"strconv"
	"strings"
)

type EnvConfig struct {
	SIPAddress    string
	SIPPort       int
	SIPDomain     string
	SIPUsername   string
	AIEnabled     bool
	AIProvider    string
	QwenAPIKey    string
	QwenModel     string
	QwenBaseURL   string
	MusicFile     string
	RecordingsDir string
	SpeechEnabled bool
	ASRProvider   string
	TTSProvider   string
	TencentAppID      string
	TencentSecretID   string
	TencentSecretKey  string
	TencentASRModel   string
	TencentASRLang    string
	TencentTTSVoice   string
	TencentTTSSpeed   int
	TencentTTSVolume  int
	AliyunAppKey          string
	AliyunAccessKeyID     string
	AliyunAccessKeySecret string
	AliyunASRModel        string
	AliyunASRLang         string
	AliyunTTSVoice        string
	BaiduAppID     string
	BaiduAPIKey    string
	BaiduSecretKey string
	BaiduASRModel  string
	BaiduASRLang   string
	BaiduTTSVoice  string
	XfyunAppID     string
	XfyunAPIKey    string
	XfyunAPISecret string
	XfyunASRModel  string
	XfyunASRLang   string
	XfyunTTSVoice  string
	AzureSpeechKey    string
	AzureSpeechRegion string
	AzureASRLang      string
	AzureTTSVoice     string
}

func LoadEnv(filename string) (*EnvConfig, error) {
	config := getDefaultConfig()
	file, err := os.Open(filename)
	if err != nil {
		log.Printf("配置文件 %s 不存在，使用默认配置", filename)
		return config, nil
	}
	defer file.Close()
	envMap := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			value = strings.Trim(value, "\"'")
			envMap[key] = value
		}
	}
	if v := envMap["SIP_ADDRESS"]; v != "" {
		config.SIPAddress = v
	}
	if v := envMap["SIP_PORT"]; v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			config.SIPPort = port
		}
	}
	if v := envMap["SIP_DOMAIN"]; v != "" {
		config.SIPDomain = v
	}
	if v := envMap["SIP_USERNAME"]; v != "" {
		config.SIPUsername = v
	}
	if v := envMap["AI_ENABLED"]; v != "" {
		config.AIEnabled = strings.ToLower(v) == "true"
	}
	if v := envMap["AI_PROVIDER"]; v != "" {
		config.AIProvider = v
	}
	if v := envMap["QWEN_API_KEY"]; v != "" {
		config.QwenAPIKey = v
	}
	if v := envMap["QWEN_MODEL"]; v != "" {
		config.QwenModel = v
	}
	if v := envMap["QWEN_BASE_URL"]; v != "" {
		config.QwenBaseURL = v
	}
	if v := envMap["MUSIC_FILE"]; v != "" {
		config.MusicFile = v
	}
	if v := envMap["RECORDINGS_DIR"]; v != "" {
		config.RecordingsDir = v
	}
	if v := envMap["SPEECH_ENABLED"]; v != "" {
		config.SpeechEnabled = strings.ToLower(v) == "true"
	}
	if v := envMap["ASR_PROVIDER"]; v != "" {
		config.ASRProvider = v
	}
	if v := envMap["TTS_PROVIDER"]; v != "" {
		config.TTSProvider = v
	}
	if v := envMap["TENCENT_APP_ID"]; v != "" {
		config.TencentAppID = v
	}
	if v := envMap["TENCENT_SECRET_ID"]; v != "" {
		config.TencentSecretID = v
	}
	if v := envMap["TENCENT_SECRET_KEY"]; v != "" {
		config.TencentSecretKey = v
	}
	if v := envMap["TENCENT_ASR_MODEL"]; v != "" {
		config.TencentASRModel = v
	}
	if v := envMap["TENCENT_ASR_LANGUAGE"]; v != "" {
		config.TencentASRLang = v
	}
	if v := envMap["TENCENT_TTS_VOICE"]; v != "" {
		config.TencentTTSVoice = v
	}
	if v := envMap["TENCENT_TTS_SPEED"]; v != "" {
		if speed, err := strconv.Atoi(v); err == nil {
			config.TencentTTSSpeed = speed
		}
	}
	if v := envMap["TENCENT_TTS_VOLUME"]; v != "" {
		if volume, err := strconv.Atoi(v); err == nil {
			config.TencentTTSVolume = volume
		}
	}
	if v := envMap["ALIYUN_APP_KEY"]; v != "" {
		config.AliyunAppKey = v
	}
	if v := envMap["ALIYUN_ACCESS_KEY_ID"]; v != "" {
		config.AliyunAccessKeyID = v
	}
	if v := envMap["ALIYUN_ACCESS_KEY_SECRET"]; v != "" {
		config.AliyunAccessKeySecret = v
	}
	if v := envMap["ALIYUN_ASR_MODEL"]; v != "" {
		config.AliyunASRModel = v
	}
	if v := envMap["ALIYUN_ASR_LANGUAGE"]; v != "" {
		config.AliyunASRLang = v
	}
	if v := envMap["ALIYUN_TTS_VOICE"]; v != "" {
		config.AliyunTTSVoice = v
	}
	if v := envMap["BAIDU_APP_ID"]; v != "" {
		config.BaiduAppID = v
	}
	if v := envMap["BAIDU_API_KEY"]; v != "" {
		config.BaiduAPIKey = v
	}
	if v := envMap["BAIDU_SECRET_KEY"]; v != "" {
		config.BaiduSecretKey = v
	}
	if v := envMap["BAIDU_ASR_MODEL"]; v != "" {
		config.BaiduASRModel = v
	}
	if v := envMap["BAIDU_ASR_LANGUAGE"]; v != "" {
		config.BaiduASRLang = v
	}
	if v := envMap["BAIDU_TTS_VOICE"]; v != "" {
		config.BaiduTTSVoice = v
	}
	if v := envMap["XFYUN_APP_ID"]; v != "" {
		config.XfyunAppID = v
	}
	if v := envMap["XFYUN_API_KEY"]; v != "" {
		config.XfyunAPIKey = v
	}
	if v := envMap["XFYUN_API_SECRET"]; v != "" {
		config.XfyunAPISecret = v
	}
	if v := envMap["XFYUN_ASR_MODEL"]; v != "" {
		config.XfyunASRModel = v
	}
	if v := envMap["XFYUN_ASR_LANGUAGE"]; v != "" {
		config.XfyunASRLang = v
	}
	if v := envMap["XFYUN_TTS_VOICE"]; v != "" {
		config.XfyunTTSVoice = v
	}
	if v := envMap["AZURE_SPEECH_KEY"]; v != "" {
		config.AzureSpeechKey = v
	}
	if v := envMap["AZURE_SPEECH_REGION"]; v != "" {
		config.AzureSpeechRegion = v
	}
	if v := envMap["AZURE_ASR_LANGUAGE"]; v != "" {
		config.AzureASRLang = v
	}
	if v := envMap["AZURE_TTS_VOICE"]; v != "" {
		config.AzureTTSVoice = v
	}
	log.Printf("✓ 配置文件加载成功: %s", filename)
	return config, nil
}

func getDefaultConfig() *EnvConfig {
	return &EnvConfig{
		SIPAddress:       "0.0.0.0",
		SIPPort:          5060,
		SIPDomain:        "localhost",
		SIPUsername:      "server",
		AIEnabled:        false,
		AIProvider:       "qwen",
		QwenModel:        "qwen-turbo",
		QwenBaseURL:      "https://dashscope.aliyuncs.com/api/v1",
		MusicFile:        "static/music/music.wav",
		RecordingsDir:    "recordings",
		SpeechEnabled:    false,
		ASRProvider:      "tencent",
		TTSProvider:      "tencent",
		TencentASRModel:  "16k_zh",
		TencentASRLang:   "zh",
		TencentTTSVoice:  "1001",
		TencentTTSSpeed:  0,
		TencentTTSVolume: 0,
	}
}

func (c *EnvConfig) GetAPIKey(provider string) string {
	if provider == "qwen" {
		return c.QwenAPIKey
	}
	return ""
}

func (c *EnvConfig) GetModel(provider string) string {
	if provider == "qwen" {
		return c.QwenModel
	}
	return ""
}

func (c *EnvConfig) GetBaseURL(provider string) string {
	if provider == "qwen" {
		return c.QwenBaseURL
	}
	return ""
}

func (c *EnvConfig) Print() {
	log.Println("========================================")
	log.Println("当前配置:")
	log.Println("========================================")
	log.Printf("SIP 地址:    %s:%d", c.SIPAddress, c.SIPPort)
	log.Printf("SIP 域名:    %s", c.SIPDomain)
	log.Printf("SIP 用户名:  %s", c.SIPUsername)
	log.Printf("AI 启用:     %v", c.AIEnabled)
	if c.AIEnabled {
		log.Printf("AI 提供商:   %s", c.AIProvider)
		log.Printf("AI 模型:     %s", c.GetModel(c.AIProvider))
		apiKey := c.GetAPIKey(c.AIProvider)
		if apiKey != "" {
			masked := maskAPIKey(apiKey)
			log.Printf("API Key:     %s", masked)
		} else {
			log.Printf("API Key:     未配置")
		}
	}
	log.Printf("语音服务:    %v", c.SpeechEnabled)
	if c.SpeechEnabled {
		log.Printf("ASR 提供商:  %s", c.ASRProvider)
		log.Printf("TTS 提供商:  %s", c.TTSProvider)
	}
	log.Printf("音乐文件:    %s", c.MusicFile)
	log.Printf("录制目录:    %s", c.RecordingsDir)
	log.Println("========================================")
}

func maskAPIKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "****" + key[len(key)-4:]
}

func (c *EnvConfig) GetASRConfig() map[string]string {
	config := make(map[string]string)
	switch c.ASRProvider {
	case "tencent":
		config["app_id"] = c.TencentAppID
		config["secret_id"] = c.TencentSecretID
		config["secret_key"] = c.TencentSecretKey
		config["model"] = c.TencentASRModel
		config["language"] = c.TencentASRLang
	case "aliyun":
		config["app_key"] = c.AliyunAppKey
		config["access_key_id"] = c.AliyunAccessKeyID
		config["access_key_secret"] = c.AliyunAccessKeySecret
		config["model"] = c.AliyunASRModel
		config["language"] = c.AliyunASRLang
	case "baidu":
		config["app_id"] = c.BaiduAppID
		config["api_key"] = c.BaiduAPIKey
		config["secret_key"] = c.BaiduSecretKey
		config["model"] = c.BaiduASRModel
		config["language"] = c.BaiduASRLang
	case "xfyun":
		config["app_id"] = c.XfyunAppID
		config["api_key"] = c.XfyunAPIKey
		config["api_secret"] = c.XfyunAPISecret
		config["model"] = c.XfyunASRModel
		config["language"] = c.XfyunASRLang
	case "azure":
		config["speech_key"] = c.AzureSpeechKey
		config["region"] = c.AzureSpeechRegion
		config["language"] = c.AzureASRLang
	}
	return config
}

func (c *EnvConfig) GetTTSConfig() map[string]string {
	config := make(map[string]string)
	switch c.TTSProvider {
	case "tencent":
		config["app_id"] = c.TencentAppID
		config["secret_id"] = c.TencentSecretID
		config["secret_key"] = c.TencentSecretKey
		config["voice"] = c.TencentTTSVoice
		config["speed"] = strconv.Itoa(c.TencentTTSSpeed)
		config["volume"] = strconv.Itoa(c.TencentTTSVolume)
	case "aliyun":
		config["app_key"] = c.AliyunAppKey
		config["access_key_id"] = c.AliyunAccessKeyID
		config["access_key_secret"] = c.AliyunAccessKeySecret
		config["voice"] = c.AliyunTTSVoice
	case "baidu":
		config["app_id"] = c.BaiduAppID
		config["api_key"] = c.BaiduAPIKey
		config["secret_key"] = c.BaiduSecretKey
		config["voice"] = c.BaiduTTSVoice
	case "xfyun":
		config["app_id"] = c.XfyunAppID
		config["api_key"] = c.XfyunAPIKey
		config["api_secret"] = c.XfyunAPISecret
		config["voice"] = c.XfyunTTSVoice
	case "azure":
		config["speech_key"] = c.AzureSpeechKey
		config["region"] = c.AzureSpeechRegion
		config["voice"] = c.AzureTTSVoice
	}
	return config
}
`
	err := os.WriteFile("config/env.go", []byte(content), 0644)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✓ config/env.go 已更新")
}
