package main

import (
	"context"
	"fmt"
	"go-sip/codec"
	"go-sip/config"
	"go-sip/speech"
	"go-sip/speech/volcengine"
	"log"
	"os"
	"time"
)

func main() {
	// 加载环境配置
	envCfg, err := config.LoadEnv(".env")
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 创建火山引擎 ASR 配置
	asrConfig := &speech.Config{
		Provider:    "volcengine",
		AppID:       envCfg.VolcengineAppID,
		AccessToken: envCfg.VolcengineAccessToken,
		ResourceID:  envCfg.VolcengineResourceID,
		ASRModel:    envCfg.VolcengineASRModel,
		ASRLanguage: envCfg.VolcengineASRLang,
	}

	// 创建 ASR 实例
	asr, err := volcengine.NewVolcengineASR(&volcengine.Config{
		AppID:       asrConfig.AppID,
		AccessToken: asrConfig.AccessToken,
		ResourceID:  asrConfig.ResourceID,
		ASRModel:    asrConfig.ASRModel,
		ASRLanguage: asrConfig.ASRLanguage,
	})
	if err != nil {
		log.Fatalf("创建 ASR 实例失败: %v", err)
	}
	defer asr.Close()

	// 读取一个录音文件（PCMU 格式）
	files, err := os.ReadDir("recordings")
	if err != nil {
		log.Fatalf("读取录音目录失败: %v", err)
	}

	if len(files) == 0 {
		log.Fatalf("没有找到录音文件")
	}

	// 使用最新的录音文件
	latestFile := files[len(files)-1]
	pcmuData, err := os.ReadFile("recordings/" + latestFile.Name())
	if err != nil {
		log.Fatalf("读取录音文件失败: %v", err)
	}

	log.Printf("📁 读取录音文件: %s (%d 字节)", latestFile.Name(), len(pcmuData))

	// 跳过 WAV 头（44 字节）
	if len(pcmuData) > 44 {
		pcmuData = pcmuData[44:]
	}

	log.Printf("🎤 PCMU 数据: %d 字节 (8kHz)", len(pcmuData))

	// 转换为 PCM 16kHz
	pcm16k := codec.ConvertPCMUToPCM16WithResampling(pcmuData, 8000, 16000)
	log.Printf("🔄 PCM 16kHz 数据: %d 字节", len(pcm16k))

	// 测试 ASR 识别
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	format := speech.AudioFormat{
		SampleRate: 16000,
		Channels:   1,
		BitDepth:   16,
		Encoding:   "pcm",
	}

	log.Printf("🔍 开始 ASR 识别...")
	text, err := asr.Recognize(ctx, pcm16k, format)
	if err != nil {
		log.Fatalf("❌ ASR 识别失败: %v", err)
	}

	if text == "" {
		fmt.Println("⚠️  未识别到内容")
	} else {
		fmt.Printf("✓ 识别结果: %s\n", text)
	}
}
