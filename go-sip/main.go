package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"go-sip/ai"
	"go-sip/audio"
	"go-sip/config"
	"go-sip/sip"
	"go-sip/speech"
	"go-sip/voiceclone"
)

var (
	envFile = flag.String("env", ".env", "环境变量配置文件路径")

	// 命令行参数（可选，会覆盖配置文件）
	addr       = flag.String("addr", "", "SIP server address")
	port       = flag.Int("port", 0, "SIP server port")
	domain     = flag.String("domain", "", "SIP domain")
	user       = flag.String("user", "", "SIP username")
	enableAI   = flag.Bool("ai", false, "启用 AI 功能")
	aiProvider = flag.String("ai-provider", "", "AI 提供商")
	aiAPIKey   = flag.String("ai-key", "", "AI API Key")
	aiModel    = flag.String("ai-model", "", "AI 模型")
)

func main() {
	flag.Parse()

	// 加载环境变量配置
	envConfig, err := config.LoadEnv(*envFile)
	if err != nil {
		log.Fatalf("加载配置文件失败: %v", err)
	}

	// 命令行参数覆盖配置文件
	if *addr != "" {
		envConfig.SIPAddress = *addr
	}
	if *port != 0 {
		envConfig.SIPPort = *port
	}
	if *domain != "" {
		envConfig.SIPDomain = *domain
	}
	if *user != "" {
		envConfig.SIPUsername = *user
	}
	if *enableAI {
		envConfig.AIEnabled = true
	}
	if *aiProvider != "" {
		envConfig.AIProvider = *aiProvider
	}
	if *aiAPIKey != "" {
		envConfig.QwenAPIKey = *aiAPIKey
	}
	if *aiModel != "" {
		envConfig.QwenModel = *aiModel
	}

	// 打印配置信息
	envConfig.Print()

	// 创建 SIP 服务器
	server := sip.NewServer(
		envConfig.SIPAddress,
		envConfig.SIPPort,
		envConfig.SIPDomain,
		envConfig.SIPUsername,
	)

	// 创建音乐播放器
	musicPlayer := audio.NewMusicPlayer()
	musicFile := envConfig.MusicFile

	// 尝试加载音乐文件
	err = musicPlayer.LoadMusic(musicFile)
	if err != nil {
		log.Printf("⚠️  音乐文件加载失败，播放功能已禁用")
	}

	server.SetMusicPlayer(musicPlayer)
	defer musicPlayer.Close()

	// 初始化 AI
	var aiManager *ai.Manager
	if envConfig.AIEnabled {
		aiManager = ai.NewManager()
		ai.RegisterAllProviders(aiManager)

		apiKey := envConfig.GetAPIKey(envConfig.AIProvider)
		if apiKey == "" {
			log.Printf("⚠️  AI 未配置 API Key")
		} else {
			// 准备 AI 配置选项
			options := make(map[string]string)
			if envConfig.AISystemPrompt != "" {
				options["system_prompt"] = envConfig.AISystemPrompt
			}
			
			aiConfig := &ai.Config{
				Provider: envConfig.AIProvider,
				APIKey:   apiKey,
				Model:    envConfig.GetModel(envConfig.AIProvider),
				BaseURL:  envConfig.GetBaseURL(envConfig.AIProvider),
				Options:  options,
			}

			if err := aiManager.Initialize(aiConfig); err != nil {
				log.Printf("⚠️  AI 初始化失败: %v", err)
			} else {
				server.SetAIManager(aiManager)
				defer aiManager.Close()
			}
		}
	}

	// 初始化语音服务
	var speechManager *speech.Manager
	if envConfig.SpeechEnabled {
		speechManager = speech.NewManager()
		speech.RegisterAllProviders(speechManager)

		// 初始化 ASR
		asrConfig := envConfig.GetASRConfig()

		if asrConfig["secret_id"] != "" || asrConfig["api_key"] != "" || asrConfig["access_token"] != "" {
			speechConfig := &speech.Config{
				Provider:    envConfig.ASRProvider,
				AppID:       asrConfig["app_id"],
				SecretID:    asrConfig["secret_id"],
				SecretKey:   asrConfig["secret_key"],
				APIKey:      asrConfig["api_key"],
				ASRModel:    asrConfig["model"],
				ASRLanguage: asrConfig["language"],
				Options:     asrConfig,
			}

			if err := speechManager.InitializeASR(speechConfig); err != nil {
				log.Printf("⚠️  ASR 初始化失败: %v", err)
			} else {
				log.Printf("✓ ASR 初始化成功")
			}
		} else {
			log.Printf("⚠️  ASR 配置不完整，跳过初始化")
		}

		// 初始化 TTS
		ttsConfig := envConfig.GetTTSConfig()
		log.Printf("🔍 TTS 配置检查: provider=%s, app_id=%s, access_token=%s",
			envConfig.TTSProvider, ttsConfig["app_id"], ttsConfig["access_token"])

		if ttsConfig["secret_id"] != "" || ttsConfig["api_key"] != "" || ttsConfig["access_token"] != "" {
			speechConfig := &speech.Config{
				Provider:  envConfig.TTSProvider,
				AppID:     ttsConfig["app_id"],
				SecretID:  ttsConfig["secret_id"],
				SecretKey: ttsConfig["secret_key"],
				APIKey:    ttsConfig["api_key"],
				TTSVoice:  ttsConfig["voice"],
				Options:   ttsConfig,
			}
			
			// 调试：打印所有 Options
			log.Printf("🔍 TTS Options:")
			for k, v := range ttsConfig {
				log.Printf("  %s: '%s'", k, v)
			}

			// 解析 speed 和 volume
			if speed := ttsConfig["speed"]; speed != "" {
				// 已经在 GetTTSConfig 中转换为字符串
			}
			if volume := ttsConfig["volume"]; volume != "" {
				// 已经在 GetTTSConfig 中转换为字符串
			}

			if err := speechManager.InitializeTTS(speechConfig); err != nil {
				log.Printf("⚠️  TTS 初始化失败: %v", err)
			} else {
				log.Printf("✓ TTS 初始化成功")
			}
		} else {
			log.Printf("⚠️  TTS 配置不完整，跳过初始化")
		}

		if speechManager.IsASRInitialized() || speechManager.IsTTSInitialized() {
			server.SetSpeechManager(speechManager)
			defer speechManager.Close()
		}
	}

	// 初始化音色克隆
	var voiceCloneManager *voiceclone.Manager
	var httpServer *http.Server
	if envConfig.VoiceCloneEnabled {
		if envConfig.VolcengineAppID == "" || envConfig.VolcengineAccessToken == "" {
			log.Printf("⚠️  音色克隆配置不完整，跳过初始化")
		} else {
			voiceCloneConfig := &voiceclone.Config{
				Provider:   envConfig.VoiceCloneProvider,
				AppID:      envConfig.VolcengineAppID,
				Token:      envConfig.VolcengineAccessToken,
				ResourceID: envConfig.VoiceCloneResourceID,
				ModelType:  envConfig.VoiceCloneModelType,
			}
			
			var err error
			voiceCloneManager, err = voiceclone.NewManager(voiceCloneConfig)
			if err != nil {
				log.Printf("⚠️  音色克隆初始化失败: %v", err)
			} else {
				// 启动 HTTP API 服务
				api := voiceclone.NewAPI(voiceCloneManager)
				mux := http.NewServeMux()
				api.RegisterRoutes(mux)
				
				httpServer = &http.Server{
					Addr:    fmt.Sprintf(":%d", envConfig.VoiceCloneAPIPort),
					Handler: mux,
				}
				
				go func() {
					log.Printf("🌐 音色克隆 API 服务启动: http://localhost:%d", envConfig.VoiceCloneAPIPort)
					if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
						log.Printf("⚠️  HTTP 服务器错误: %v", err)
					}
				}()
			}
		}
	}

	// 启动服务器
	err = server.Start()
	if err != nil {
		log.Fatalf("启动 SIP 服务器失败: %v", err)
	}
	defer server.Stop()

	log.Printf("========================================")
	log.Printf("SIP 服务器已启动")
	log.Printf("========================================")
	log.Printf("地址:     %s:%d", envConfig.SIPAddress, envConfig.SIPPort)
	log.Printf("域名:     %s", envConfig.SIPDomain)
	log.Printf("用户名:   %s", envConfig.SIPUsername)
	log.Printf("编解码器: PCMU (G.711 μ-law) - 8000 Hz, 1 声道")
	log.Printf("音乐:     %s", musicFile)
	log.Printf("录制:     %s", envConfig.RecordingsDir)
	if envConfig.AIEnabled && aiManager != nil && aiManager.IsInitialized() {
		log.Printf("AI:       %s (%s)", aiManager.GetProviderName(), envConfig.GetModel(envConfig.AIProvider))
	}
	if envConfig.SpeechEnabled && speechManager != nil {
		if speechManager.IsASRInitialized() {
			log.Printf("ASR:      %s", speechManager.GetASRProviderName())
		}
		if speechManager.IsTTSInitialized() {
			log.Printf("TTS:      %s", speechManager.GetTTSProviderName())
		}
	}
	if envConfig.VoiceCloneEnabled && voiceCloneManager != nil {
		log.Printf("音色克隆: %s (端口: %d)", voiceCloneManager.GetProviderName(), envConfig.VoiceCloneAPIPort)
	}
	log.Printf("========================================")
	log.Printf("准备接受呼叫...")
	log.Printf("========================================")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	log.Println("正在关闭...")
	
	// 关闭 HTTP 服务器
	if httpServer != nil {
		httpServer.Close()
	}
}
