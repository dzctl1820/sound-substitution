package main

import (
	"fmt"
	"os"
)

func main() {
	code := `package config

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
}

func LoadEnv(filename string) (*EnvConfig, error) {
	config := getDefaultConfig()
	file, err := os.Open(filename)
	if err != nil {
		log.Printf("配置文件不存在，使用默认配置")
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
		if p, e := strconv.Atoi(v); e == nil {
			config.SIPPort = p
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
	log.Printf("配置文件加载成功")
	return config, nil
}

func getDefaultConfig() *EnvConfig {
	return &EnvConfig{
		SIPAddress:    "0.0.0.0",
		SIPPort:       5060,
		SIPDomain:     "localhost",
		SIPUsername:   "server",
		AIEnabled:     false,
		AIProvider:    "qwen",
		QwenModel:     "qwen-turbo",
		QwenBaseURL:   "https://dashscope.aliyuncs.com/api/v1",
		MusicFile:     "static/music/music.wav",
		RecordingsDir: "recordings",
	}
}

func (c *EnvConfig) GetAPIKey(p string) string {
	if p == "qwen" {
		return c.QwenAPIKey
	}
	return ""
}

func (c *EnvConfig) GetModel(p string) string {
	if p == "qwen" {
		return c.QwenModel
	}
	return ""
}

func (c *EnvConfig) GetBaseURL(p string) string {
	if p == "qwen" {
		return c.QwenBaseURL
	}
	return ""
}

func (c *EnvConfig) Print() {
	log.Println("========================================")
	log.Printf("SIP: %s:%d, 域名: %s", c.SIPAddress, c.SIPPort, c.SIPDomain)
	log.Printf("AI: %v (%s)", c.AIEnabled, c.AIProvider)
	if c.AIEnabled && c.QwenAPIKey != "" {
		masked := c.QwenAPIKey
		if len(masked) > 8 {
			masked = masked[:4] + "****" + masked[len(masked)-4:]
		}
		log.Printf("API Key: %s", masked)
	}
	log.Println("========================================")
}
`

	err := os.WriteFile("config/env.go", []byte(code), 0644)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("✓ config/env.go 创建成功")
}
