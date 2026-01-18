# Go-SIP 智能语音服务器

一个基于 Go 语言开发的 SIP 语音服务器，集成了 AI 对话、语音识别（ASR）、语音合成（TTS）和音色克隆功能。

## ✨ 主要特性

- 🎯 **SIP 协议支持** - 完整的 SIP 服务器实现，支持语音通话
- 🤖 **多 AI 平台集成** - 支持阿里云千问、OpenAI、Claude、Gemini 等多个 AI 平台
- 🎤 **语音识别（ASR）** - 支持腾讯云、阿里云、百度、讯飞、Azure、火山引擎等多个语音识别服务
- 🔊 **语音合成（TTS）** - 支持多平台语音合成，提供丰富的音色选择
- 🎭 **音色克隆** - 支持火山引擎音色克隆功能，可自定义语音音色
- 📞 **实时语音交互** - 支持实时语音对话，AI 智能应答
- 🎵 **音乐播放** - 支持等待音乐播放
- 📝 **通话录音** - 自动录制通话内容

## 📋 系统要求

- Go 1.24.0 或更高版本
- 支持的操作系统：Windows、Linux、macOS

## 🚀 快速开始

### 1. 克隆项目

```bash
git clone <repository-url>
cd go-sip
```

### 2. 安装依赖

```bash
go mod download
```

### 3. 配置环境变量

复制示例配置文件并填入你的 API 密钥：

```bash
# 主配置文件
cp .env.example .env

# AI 配置（可选）
cp ai/.env.ai.example ai/.env.ai

# SIP 配置（可选）
cp config/.env.sip.example config/.env.sip

# 语音服务配置（可选）
cp speech/.env.speech.example speech/.env.speech

# 音色克隆配置（可选）
cp voiceclone/.env.voiceclone.example voiceclone/.env.voiceclone
```

编辑 `.env` 文件，填入你的配置信息：

```bash
# 基础 SIP 配置
SIP_ADDRESS=0.0.0.0
SIP_PORT=5060
SIP_DOMAIN=localhost
SIP_USERNAME=server

# AI 配置
AI_ENABLED=true
AI_PROVIDER=qwen
QWEN_API_KEY=your_api_key_here

# 语音服务配置
SPEECH_ENABLED=true
ASR_PROVIDER=volcengine
TTS_PROVIDER=volcengine
VOLCENGINE_APP_ID=your_app_id
VOLCENGINE_ACCESS_TOKEN=your_token
```

### 4. 编译运行

```bash
# 编译
go build -o go-sip.exe

# 运行
./go-sip.exe
```

或者直接运行：

```bash
go run main.go
```

### 5. 使用命令行参数（可选）

```bash
./go-sip.exe -addr 0.0.0.0 -port 5060 -domain localhost -user server -ai -ai-provider qwen
```

## 📖 配置说明

### SIP 服务器配置

| 参数 | 说明 | 默认值 |
|------|------|--------|
| `SIP_ADDRESS` | SIP 服务器监听地址 | `0.0.0.0` |
| `SIP_PORT` | SIP 服务器端口 | `5060` |
| `SIP_DOMAIN` | SIP 域名 | `localhost` |
| `SIP_USERNAME` | SIP 用户名 | `server` |

### AI 配置

支持的 AI 提供商：

- **阿里云千问（Qwen）** - 推荐使用
- **OpenAI（GPT）** - GPT-3.5/GPT-4
- **Anthropic Claude** - Claude 3 系列
- **Google Gemini** - Gemini Pro
- **百度文心一言（ERNIE）**
- **讯飞星火（Spark）**
- **智谱 AI（ChatGLM）**
- **月之暗面（Moonshot/Kimi）**
- **零一万物（Yi）**

配置示例：

```bash
AI_ENABLED=true
AI_PROVIDER=qwen
QWEN_API_KEY=sk-xxxxx
QWEN_MODEL=qwen-plus
AI_SYSTEM_PROMPT=你是一个友好的AI助手
```

### 语音服务配置

#### ASR（语音识别）

支持的提供商：
- 腾讯云
- 阿里云
- 百度
- 讯飞
- Azure
- 火山引擎（推荐）

#### TTS（语音合成）

支持的提供商：
- 腾讯云
- 阿里云
- 百度
- 讯飞
- Azure
- 火山引擎（推荐）

配置示例：

```bash
SPEECH_ENABLED=true
ASR_PROVIDER=volcengine
TTS_PROVIDER=volcengine
VOLCENGINE_APP_ID=your_app_id
VOLCENGINE_ACCESS_TOKEN=your_token
VOLCENGINE_TTS_VOICE=zh_female_shuangkuaisisi_moon_bigtts
```

### 音色克隆配置

支持火山引擎音色克隆功能：

```bash
VOICE_CLONE_ENABLED=true
VOICE_CLONE_PROVIDER=volcengine
VOICE_CLONE_RESOURCE_ID=seed-icl-2.0
VOICE_CLONE_MODEL_TYPE=4
VOICE_CLONE_API_PORT=8089
```

启用后，可通过 HTTP API 进行音色克隆操作。

## 🎯 使用场景

- **智能客服** - 自动接听电话，AI 智能应答
- **语音助手** - 语音交互式助手
- **电话机器人** - 自动外呼、问卷调查
- **语音导航** - IVR 语音导航系统
- **会议录音** - 自动录制会议内容

## 📁 项目结构

```
go-sip/
├── ai/                 # AI 模块
│   ├── interface.go    # AI 接口定义
│   ├── manager.go      # AI 管理器
│   ├── providers.go    # AI 提供商注册
│   └── qwen/          # 千问实现
├── audio/             # 音频处理模块
│   ├── musicplayer.go # 音乐播放器
│   ├── recorder.go    # 录音器
│   └── wav.go         # WAV 文件处理
├── codec/             # 编解码器
│   ├── converter.go   # 格式转换
│   └── pcmu.go        # PCMU 编解码
├── config/            # 配置模块
│   ├── config.go      # 配置结构
│   └── env.go         # 环境变量加载
├── rtp/               # RTP 协议
│   └── session.go     # RTP 会话
├── sip/               # SIP 协议
│   ├── server.go      # SIP 服务器
│   ├── handler.go     # 消息处理
│   ├── dialog.go      # 对话管理
│   └── voice_handler.go # 语音处理
├── speech/            # 语音服务模块
│   ├── interface.go   # 语音接口
│   ├── manager.go     # 语音管理器
│   ├── tencent/       # 腾讯云实现
│   └── volcengine/    # 火山引擎实现
├── voiceclone/        # 音色克隆模块
│   ├── api.go         # HTTP API
│   ├── manager.go     # 克隆管理器
│   └── volcengine/    # 火山引擎实现
├── static/            # 静态资源
│   └── music/         # 音乐文件
├── recordings/        # 录音文件
├── .env.example       # 配置示例
└── main.go            # 主程序入口
```

## 🔧 开发工具

项目提供了一些实用工具：

```
tools/
├── convert_music.go          # 音乐格式转换
├── generate_env_config.go    # 生成环境配置
├── generate_piano_music.go   # 生成钢琴音乐
├── generate_test_audio.go    # 生成测试音频
├── test_asr_format.go        # 测试 ASR 格式
└── test_pcmu_decode.go       # 测试 PCMU 解码
```

## 📝 API 文档

### 音色克隆 API

当启用音色克隆功能后，会在指定端口启动 HTTP API 服务。

**基础 URL**: `http://localhost:8089`

详细 API 文档请参考 `voiceclone/` 目录下的文档。

## 🐛 故障排查

### 常见问题

1. **SIP 服务器启动失败**
   - 检查端口 5060 是否被占用
   - 确认防火墙设置

2. **AI 功能无法使用**
   - 检查 API Key 是否正确
   - 确认网络连接正常
   - 查看日志中的错误信息

3. **语音识别/合成失败**
   - 确认服务商配置正确
   - 检查 AppID 和 Token 是否有效
   - 查看音频格式是否支持

4. **音色克隆功能异常**
   - 确认火山引擎配置正确
   - 检查 Resource ID 和模型类型匹配
   - 查看 HTTP API 日志

## 🤝 贡献

欢迎提交 Issue 和 Pull Request！

## 📄 许可证

本项目采用 MIT 许可证。

## 🔗 相关链接

- [阿里云千问](https://dashscope.console.aliyun.com/)
- [火山引擎语音服务](https://console.volcengine.com/speech)
- [腾讯云语音服务](https://console.cloud.tencent.com/)
- [SIP 协议规范](https://www.rfc-editor.org/rfc/rfc3261)

## 📮 联系方式

如有问题或建议，请通过 Issue 联系我们。

---

**注意**: 使用本项目前，请确保你已经获得了相应服务商的 API 密钥，并遵守各服务商的使用条款。
