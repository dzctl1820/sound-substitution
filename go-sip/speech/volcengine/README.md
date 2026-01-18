# 火山引擎语音服务集成

本项目已集成火山引擎的语音识别（ASR）和语音合成（TTS）服务。

## 配置说明

### 1. 获取火山引擎凭证

访问 [火山引擎控制台](https://console.volcengine.com/speech) 获取以下信息：

- **AppID**: 应用 ID
- **Access Token**: 访问令牌
- **Resource ID**: 资源 ID（可选，会根据音色自动选择）

### 2. 配置环境变量

在 `.env` 文件中添加以下配置：

```bash
# 启用语音服务
SPEECH_ENABLED=true

# 选择火山引擎作为提供商
ASR_PROVIDER=volcengine
TTS_PROVIDER=volcengine

# 火山引擎配置
VOLCENGINE_APP_ID=your_app_id
VOLCENGINE_ACCESS_TOKEN=your_access_token
VOLCENGINE_RESOURCE_ID=  # 可选，留空会自动选择

# ASR 配置
VOLCENGINE_ASR_MODEL=bigmodel
VOLCENGINE_ASR_LANGUAGE=zh-CN

# TTS 配置
VOLCENGINE_TTS_VOICE=zh_female_qingxin
VOLCENGINE_TTS_FORMAT=pcm
```

## 可用配置选项

### ASR 模型

- `bigmodel`: 大模型（推荐）
- `streaming`: 流式模型

### TTS 音色

- `zh_female_qingxin`: 清新女声
- `zh_male_chunhou`: 醇厚男声
- `zh_female_wanxin`: 婉心女声
- `zh_male_qingse`: 清瑟男声
- `S_*`: MegaTTS 音色（需要特殊权限）

### TTS 音频格式

- `pcm`: PCM 格式（推荐，用于 SIP）
- `mp3`: MP3 格式
- `wav`: WAV 格式

## Resource ID 说明

Resource ID 会根据音色自动选择：

- 普通音色: `volc.service_type.10029`
- MegaTTS 音色（S_ 开头）: `volc.megatts.default`
- 大模型 ASR: `volc.bigmodel.sauc`

如果需要自定义，可以在 `.env` 中设置 `VOLCENGINE_RESOURCE_ID`。

## 协议说明

火山引擎使用自定义的二进制协议进行通信，包括：

- **消息类型**: 全量请求、音频流、服务器响应等
- **事件类型**: 连接管理、会话管理、任务请求等
- **序列化**: JSON
- **压缩**: 可选 GZIP

详细协议实现见 `protocols.go`。

## 使用示例

### 语音识别（ASR）

```go
import "go-sip/speech/volcengine"

config := &volcengine.Config{
    AppID:       "your_app_id",
    AccessToken: "your_access_token",
    ASRModel:    "bigmodel",
    ASRLanguage: "zh-CN",
}

asr, err := volcengine.NewVolcengineASR(config)
if err != nil {
    log.Fatal(err)
}

// 流式识别
audioStream := make(chan []byte)
resultChan, errorChan := asr.RecognizeStream(ctx, audioStream, format)

// 处理结果
for result := range resultChan {
    if result.IsFinal {
        fmt.Println("识别结果:", result.Text)
    }
}
```

### 语音合成（TTS）

```go
import "go-sip/speech/volcengine"

config := &volcengine.Config{
    AppID:       "your_app_id",
    AccessToken: "your_access_token",
    TTSVoice:    "zh_female_qingxin",
    TTSFormat:   "pcm",
}

tts, err := volcengine.NewVolcengineTTS(config)
if err != nil {
    log.Fatal(err)
}

// 流式合成
audioChan, errorChan, format := tts.SynthesizeStream(ctx, "你好，世界")

// 处理音频流
for audioChunk := range audioChan {
    // 播放或保存音频
}
```

## 注意事项

1. **采样率**: 火山引擎 TTS 默认输出 16kHz，需要根据 SIP 编解码器进行转换
2. **音频格式**: 建议使用 PCM 格式以获得最佳兼容性
3. **连接管理**: 每次会话需要先建立连接，使用完毕后关闭连接
4. **错误处理**: 注意监听错误通道，及时处理连接异常

## 从腾讯云迁移

如果你之前使用腾讯云语音服务，只需修改 `.env` 文件：

```bash
# 将这两行
ASR_PROVIDER=tencent
TTS_PROVIDER=tencent

# 改为
ASR_PROVIDER=volcengine
TTS_PROVIDER=volcengine
```

然后添加火山引擎的配置信息即可。代码无需修改。

## 故障排查

### 连接失败

- 检查 AppID 和 Access Token 是否正确
- 确认网络连接正常
- 查看日志中的 LogID 用于问题追踪

### 识别/合成失败

- 检查音频格式是否正确（采样率、声道数等）
- 确认 Resource ID 与音色/模型匹配
- 查看错误消息中的详细信息

### 性能问题

- 使用流式接口而非一次性接口
- 适当调整音频块大小
- 考虑使用连接池复用连接
