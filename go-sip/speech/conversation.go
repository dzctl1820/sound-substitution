package speech

import (
	"context"
	"go-sip/codec"
	"log"
	"sync"
	"time"
)

// ConversationHandler 实时语音对话处理器
type ConversationHandler struct {
	speechManager *Manager
	aiChat        AIChat
	
	// 音频缓冲
	audioBuffer    []byte
	bufferMutex    sync.Mutex
	bufferDuration time.Duration
	
	// 状态
	isProcessing   bool
	processingMu   sync.Mutex
	
	// 配置
	silenceTimeout time.Duration // 静音超时时间
	minAudioLength int           // 最小音频长度
	
	// 回调
	onRecognized func(text string)
	onAIResponse func(text string)
	onAudioReady func(audioData []byte, format AudioFormat)
}

// AIChat AI 对话接口
type AIChat interface {
	Chat(ctx context.Context, message string) (string, error)
}

// NewConversationHandler 创建对话处理器
func NewConversationHandler(speechManager *Manager, aiChat AIChat) *ConversationHandler {
	return &ConversationHandler{
		speechManager:  speechManager,
		aiChat:         aiChat,
		audioBuffer:    make([]byte, 0, 32000), // 1秒 @ 16kHz 16bit mono
		bufferDuration: 500 * time.Millisecond,  // 缓冲 500ms
		silenceTimeout: 1 * time.Second,
		minAudioLength: 8000, // 最小 0.25 秒
	}
}

// SetCallbacks 设置回调函数
func (h *ConversationHandler) SetCallbacks(
	onRecognized func(string),
	onAIResponse func(string),
	onAudioReady func([]byte, AudioFormat),
) {
	h.onRecognized = onRecognized
	h.onAIResponse = onAIResponse
	h.onAudioReady = onAudioReady
}

// ProcessAudioChunk 处理音频块（实时调用）
func (h *ConversationHandler) ProcessAudioChunk(audioData []byte) {
	h.bufferMutex.Lock()
	h.audioBuffer = append(h.audioBuffer, audioData...)
	bufferLen := len(h.audioBuffer)
	h.bufferMutex.Unlock()
	
	// 当缓冲区达到一定大小时，触发识别
	if bufferLen >= 16000 { // 约 0.5 秒 @ 16kHz 16bit mono
		h.tryProcessBuffer()
	}
}

// tryProcessBuffer 尝试处理缓冲区
func (h *ConversationHandler) tryProcessBuffer() {
	h.processingMu.Lock()
	if h.isProcessing {
		h.processingMu.Unlock()
		return
	}
	h.isProcessing = true
	h.processingMu.Unlock()
	
	go h.processBufferedAudio()
}

// processBufferedAudio 处理缓冲的音频
func (h *ConversationHandler) processBufferedAudio() {
	defer func() {
		h.processingMu.Lock()
		h.isProcessing = false
		h.processingMu.Unlock()
	}()
	
	// 获取缓冲区数据
	h.bufferMutex.Lock()
	if len(h.audioBuffer) < h.minAudioLength {
		h.bufferMutex.Unlock()
		return
	}
	audioData := make([]byte, len(h.audioBuffer))
	copy(audioData, h.audioBuffer)
	h.audioBuffer = h.audioBuffer[:0] // 清空缓冲区
	h.bufferMutex.Unlock()
	
	log.Printf("🎤 开始处理音频: %d 字节 PCMU", len(audioData))
	
	// 1. PCMU 转 PCM 并重采样到 16kHz（豆包 ASR 只支持 16kHz）
	pcm16k := codec.ConvertPCMUToPCM16WithResampling(audioData, 8000, 16000)
	log.Printf("🔄 PCMU -> PCM: %d 字节 -> %d 字节", len(audioData), len(pcm16k))
	
	// 2. ASR 识别
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	
	format := AudioFormat{
		SampleRate: 16000, // 豆包 ASR 只支持 16kHz
		Channels:   1,
		BitDepth:   16,
		Encoding:   "pcm",
	}
	
	text, err := h.speechManager.Recognize(ctx, pcm16k, format)
	if err != nil {
		log.Printf("❌ ASR 识别失败: %v", err)
		return
	}
	
	if text == "" {
		log.Printf("⚠️  ASR 未识别到内容")
		return
	}
	
	log.Printf("✓ ASR 识别结果: %s", text)
	if h.onRecognized != nil {
		h.onRecognized(text)
	}
	
	// 2. AI 对话
	aiResponse, err := h.aiChat.Chat(ctx, text)
	if err != nil {
		log.Printf("❌ AI 对话失败: %v", err)
		return
	}
	
	log.Printf("🤖 AI 回复: %s", aiResponse)
	if h.onAIResponse != nil {
		h.onAIResponse(aiResponse)
	}
	
	// 3. TTS 合成
	audioResponse, audioFormat, err := h.speechManager.Synthesize(ctx, aiResponse)
	if err != nil {
		log.Printf("❌ TTS 合成失败: %v", err)
		return
	}
	
	log.Printf("🔊 TTS 合成成功: %d 字节", len(audioResponse))
	if h.onAudioReady != nil {
		h.onAudioReady(audioResponse, audioFormat)
	}
}

// StartStreamProcessing 启动流式处理（用于持续对话）
func (h *ConversationHandler) StartStreamProcessing(ctx context.Context, audioStream <-chan []byte) (<-chan []byte, <-chan error) {
	outputStream := make(chan []byte, 100)
	errorChan := make(chan error, 1)
	
	go func() {
		defer close(outputStream)
		defer close(errorChan)
		
		// 创建 ASR 流
		format := AudioFormat{
			SampleRate: 16000, // 豆包 ASR 只支持 16kHz
			Channels:   1,
			BitDepth:   16,
			Encoding:   "pcm",
		}
		
		// 创建重采样通道
		resampledStream := make(chan []byte, 100)
		go func() {
			defer close(resampledStream)
			for audioChunk := range audioStream {
				// PCMU (8kHz) -> PCM (16kHz)
				pcm16k := codec.ConvertPCMUToPCM16WithResampling(audioChunk, 8000, 16000)
				select {
				case <-ctx.Done():
					return
				case resampledStream <- pcm16k:
				}
			}
		}()
		
		resultChan, asrErrorChan := h.speechManager.RecognizeStream(ctx, resampledStream, format)
		
		// 处理识别结果
		var lastFinalText string
		for {
			select {
			case <-ctx.Done():
				return
				
			case err := <-asrErrorChan:
				if err != nil {
					log.Printf("❌ ASR 流错误: %v", err)
					errorChan <- err
				}
				return
				
			case result, ok := <-resultChan:
				if !ok {
					return
				}
				
				// 只处理最终结果
				if !result.IsFinal {
					continue
				}
				
				// 避免重复处理
				if result.Text == lastFinalText {
					continue
				}
				lastFinalText = result.Text
				
				log.Printf("✓ ASR 最终结果: %s", result.Text)
				if h.onRecognized != nil {
					h.onRecognized(result.Text)
				}
				
				// AI 对话
				aiResponse, err := h.aiChat.Chat(ctx, result.Text)
				if err != nil {
					log.Printf("❌ AI 对话失败: %v", err)
					continue
				}
				
				log.Printf("🤖 AI 回复: %s", aiResponse)
				if h.onAIResponse != nil {
					h.onAIResponse(aiResponse)
				}
				
				// TTS 合成并流式输出
				audioChan, ttsErrorChan, _ := h.speechManager.SynthesizeStream(ctx, aiResponse)
				
				// 转发 TTS 音频流
				go func() {
					for audioChunk := range audioChan {
						select {
						case <-ctx.Done():
							return
						case outputStream <- audioChunk:
						}
					}
				}()
				
				// 监听 TTS 错误
				go func() {
					for err := range ttsErrorChan {
						if err != nil {
							log.Printf("❌ TTS 流错误: %v", err)
						}
					}
				}()
			}
		}
	}()
	
	return outputStream, errorChan
}

// Reset 重置处理器状态
func (h *ConversationHandler) Reset() {
	h.bufferMutex.Lock()
	h.audioBuffer = h.audioBuffer[:0]
	h.bufferMutex.Unlock()
	
	h.processingMu.Lock()
	h.isProcessing = false
	h.processingMu.Unlock()
}

