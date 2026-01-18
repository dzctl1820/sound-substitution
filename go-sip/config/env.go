package config

import (
	"bufio"
	"log"
	"os"
	"path/filepath"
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
	AISystemPrompt string // AI 系统提示词
	MusicFile     string
	RecordingsDir string
	
	// 语音服务配置
	SpeechEnabled bool
	ASRProvider   string
	TTSProvider   string
	
	// 腾讯云
	TencentAppID      string
	TencentSecretID   string
	TencentSecretKey  string
	TencentASRModel   string
	TencentASRLang    string
	TencentTTSVoice   string
	TencentTTSSpeed   int
	TencentTTSVolume  int
	
	// 阿里云
	AliyunAppKey          string
	AliyunAccessKeyID     string
	AliyunAccessKeySecret string
	AliyunASRModel        string
	AliyunASRLang         string
	AliyunTTSVoice        string
	
	// 百度
	BaiduAppID     string
	BaiduAPIKey    string
	BaiduSecretKey string
	BaiduASRModel  string
	BaiduASRLang   string
	BaiduTTSVoice  string
	
	// 讯飞
	XfyunAppID     string
	XfyunAPIKey    string
	XfyunAPISecret string
	XfyunASRModel  string
	XfyunASRLang   string
	XfyunTTSVoice  string
	
	// Azure
	AzureSpeechKey    string
	AzureSpeechRegion string
	AzureASRLang      string
	AzureTTSVoice     string
	
	// 火山引擎
	VolcengineAppID          string
	VolcengineAccessToken    string
	VolcengineResourceID     string // 兼容旧配置
	VolcengineASRResourceID  string
	VolcengineTTSResourceID  string
	VolcengineASRModel       string
	VolcengineASRLang        string
	VolcengineTTSVoice       string
	VolcengineTTSFormat      string
	
	// 火山引擎网络配置
	VolcengineProxy      string
	VolcengineDNSServers string
	VolcengineAPIIP      string
	
	// 音色克隆
	VoiceCloneEnabled    bool
	VoiceCloneProvider   string
	VoiceCloneResourceID string
	VoiceCloneModelType  int
	VoiceCloneAPIPort    int
}

// LoadEnv 加载环境变量配置（支持多文件）
func LoadEnv(filename string) (*EnvConfig, error) {
	config := getDefaultConfig()
	
	// 加载主配置文件
	envMap := make(map[string]string)
	if err := loadEnvFile(filename, envMap); err != nil {
		log.Printf("⚠️  无法打开主配置文件: %v", err)
	}
	
	// 加载模块化配置文件
	moduleFiles := []string{
		"config/.env.sip",
		"ai/.env.ai",
		"speech/.env.speech",
		"voiceclone/.env.voiceclone",
	}
	
	for _, moduleFile := range moduleFiles {
		if err := loadEnvFile(moduleFile, envMap); err != nil {
			log.Printf("⚠️  无法加载模块配置 %s: %v", moduleFile, err)
		}
	}
	
	// 解析配置
	parseEnvMap(envMap, config)
	
	log.Printf("🔍 配置加载完成 (共 %d 项)", len(envMap))
	
	return config, nil
}
func loadEnvFile(filename string, envMap map[string]string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			value = strings.Trim(value, `"'`)
			envMap[key] = value
		}
	}
	
	log.Printf("✓ 加载配置文件: %s", filepath.Base(filename))
	return nil
}

// parseEnvMap 解析环境变量映射到配置结构
func parseEnvMap(envMap map[string]string, config *EnvConfig) {
	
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
	if v := envMap["AI_SYSTEM_PROMPT"]; v != "" {
		config.AISystemPrompt = v
	}
	if v := envMap["MUSIC_FILE"]; v != "" {
		config.MusicFile = v
	}
	if v := envMap["RECORDINGS_DIR"]; v != "" {
		config.RecordingsDir = v
	}
	
	// 语音服务配置
	if v := envMap["SPEECH_ENABLED"]; v != "" {
		config.SpeechEnabled = strings.ToLower(v) == "true"
	}
	if v := envMap["ASR_PROVIDER"]; v != "" {
		config.ASRProvider = v
	}
	if v := envMap["TTS_PROVIDER"]; v != "" {
		config.TTSProvider = v
	}
	
	// 腾讯云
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
	
	// 阿里云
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
	
	// 百度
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
	
	// 讯飞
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
	
	// Azure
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
	
	// 火山引擎
	if v := envMap["VOLCENGINE_APP_ID"]; v != "" {
		config.VolcengineAppID = v
	}
	if v := envMap["VOLCENGINE_ACCESS_TOKEN"]; v != "" {
		config.VolcengineAccessToken = v
	}
	// 兼容旧配置
	if v := envMap["VOLCENGINE_RESOURCE_ID"]; v != "" {
		config.VolcengineResourceID = v
	}
	// ASR Resource ID
	if v := envMap["VOLCENGINE_ASR_RESOURCE_ID"]; v != "" {
		config.VolcengineASRResourceID = v
	} else if config.VolcengineResourceID != "" {
		config.VolcengineASRResourceID = config.VolcengineResourceID
	}
	// TTS Resource ID
	if v := envMap["VOLCENGINE_TTS_RESOURCE_ID"]; v != "" {
		config.VolcengineTTSResourceID = v
	}
	if v := envMap["VOLCENGINE_ASR_MODEL"]; v != "" {
		config.VolcengineASRModel = v
	}
	if v := envMap["VOLCENGINE_ASR_LANGUAGE"]; v != "" {
		config.VolcengineASRLang = v
	}
	if v := envMap["VOLCENGINE_TTS_VOICE"]; v != "" {
		config.VolcengineTTSVoice = v
	}
	if v := envMap["VOLCENGINE_TTS_FORMAT"]; v != "" {
		config.VolcengineTTSFormat = v
	}
	
	// 火山引擎网络配置
	if v := envMap["VOLCENGINE_PROXY"]; v != "" {
		config.VolcengineProxy = v
	}
	if v := envMap["VOLCENGINE_DNS_SERVERS"]; v != "" {
		config.VolcengineDNSServers = v
	}
	if v := envMap["VOLCENGINE_API_IP"]; v != "" {
		config.VolcengineAPIIP = v
	}
	
	// 音色克隆
	if v := envMap["VOICE_CLONE_ENABLED"]; v != "" {
		config.VoiceCloneEnabled = strings.ToLower(v) == "true"
	}
	if v := envMap["VOICE_CLONE_PROVIDER"]; v != "" {
		config.VoiceCloneProvider = v
	}
	if v := envMap["VOICE_CLONE_RESOURCE_ID"]; v != "" {
		config.VoiceCloneResourceID = v
	}
	if v := envMap["VOICE_CLONE_MODEL_TYPE"]; v != "" {
		if modelType, err := strconv.Atoi(v); err == nil {
			config.VoiceCloneModelType = modelType
		}
	}
	if v := envMap["VOICE_CLONE_API_PORT"]; v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			config.VoiceCloneAPIPort = port
		}
	}
	
	log.Printf("🔍 火山引擎配置加载完成:")
	log.Printf("  AppID: '%s'", config.VolcengineAppID)
	log.Printf("  AccessToken: '%s'", config.VolcengineAccessToken)
	log.Printf("  ASR ResourceID: '%s'", config.VolcengineASRResourceID)
	log.Printf("  TTS ResourceID: '%s'", config.VolcengineTTSResourceID)
	log.Printf("  ASRModel: '%s'", config.VolcengineASRModel)
	log.Printf("  音色克隆: %v", config.VoiceCloneEnabled)
}

func getDefaultConfig() *EnvConfig {
	return &EnvConfig{
		SIPAddress:           "0.0.0.0",
		SIPPort:              5060,
		SIPDomain:            "localhost",
		SIPUsername:          "server",
		AIEnabled:            false,
		AIProvider:           "qwen",
		QwenModel:            "qwen-turbo",
		QwenBaseURL:          "https://dashscope.aliyuncs.com/api/v1",
		MusicFile:            "static/music/music.wav",
		RecordingsDir:        "recordings",
		SpeechEnabled:        false,
		ASRProvider:          "tencent",
		TTSProvider:          "tencent",
		TencentASRModel:      "16k_zh",
		TencentASRLang:       "zh",
		TencentTTSVoice:      "1001",
		TencentTTSSpeed:      0,
		TencentTTSVolume:     0,
		VoiceCloneEnabled:    false,
		VoiceCloneProvider:   "volcengine",
		VoiceCloneResourceID: "seed-icl-2.0",
		VoiceCloneModelType:  4,
		VoiceCloneAPIPort:    8089,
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
	case "volcengine":
		config["app_id"] = c.VolcengineAppID
		config["access_token"] = c.VolcengineAccessToken
		config["asr_resource_id"] = c.VolcengineASRResourceID
		config["model"] = c.VolcengineASRModel
		config["language"] = c.VolcengineASRLang
		config["secret_key"] = c.VolcengineAccessToken // 用于适配器
		
		// 网络配置
		if c.VolcengineProxy != "" {
			config["proxy"] = c.VolcengineProxy
		}
		if c.VolcengineDNSServers != "" {
			config["dns_servers"] = c.VolcengineDNSServers
		}
		if c.VolcengineAPIIP != "" {
			config["api_ip"] = c.VolcengineAPIIP
		}
		
		log.Printf("🔍 GetASRConfig 返回值:")
		log.Printf("  app_id: '%s'", config["app_id"])
		log.Printf("  access_token: '%s'", config["access_token"])
		log.Printf("  resource_id: '%s'", config["resource_id"])
		log.Printf("  model: '%s'", config["model"])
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
	case "volcengine":
		config["app_id"] = c.VolcengineAppID
		config["access_token"] = c.VolcengineAccessToken
		config["tts_resource_id"] = c.VolcengineTTSResourceID
		config["voice"] = c.VolcengineTTSVoice
		config["format"] = c.VolcengineTTSFormat
		config["secret_key"] = c.VolcengineAccessToken // 用于适配器
	}
	
	return config
}
