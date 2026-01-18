package speech

import (
	"context"
	"go-sip/speech/tencent"
	"go-sip/speech/volcengine"
	"log"
)

// RegisterAllProviders 注册所有语音服务提供商
func RegisterAllProviders(manager *Manager) {
	// 注册腾讯云
	manager.RegisterASRProvider("tencent", func(config *Config) (ASRProvider, error) {
		tencentConfig := &tencent.Config{
			Provider:    config.Provider,
			AppID:       config.AppID,
			SecretID:    config.SecretID,
			SecretKey:   config.SecretKey,
			ASRModel:    config.ASRModel,
			ASRLanguage: config.ASRLanguage,
		}
		impl, err := tencent.NewTencentASR(tencentConfig)
		if err != nil {
			return nil, err
		}
		return &tencentASRAdapter{impl: impl}, nil
	})
	
	manager.RegisterTTSProvider("tencent", func(config *Config) (TTSProvider, error) {
		tencentConfig := &tencent.Config{
			Provider:  config.Provider,
			AppID:     config.AppID,
			SecretID:  config.SecretID,
			SecretKey: config.SecretKey,
			TTSVoice:  config.TTSVoice,
			TTSSpeed:  config.TTSSpeed,
			TTSVolume: config.TTSVolume,
		}
		impl, err := tencent.NewTencentTTS(tencentConfig)
		if err != nil {
			return nil, err
		}
		return &tencentTTSAdapter{impl: impl}, nil
	})
	
	// 注册火山引擎
	manager.RegisterASRProvider("volcengine", func(config *Config) (ASRProvider, error) {
		asrResourceID := config.Options["asr_resource_id"]
		log.Printf("🔍 从 Options 获取 ASR ResourceID: '%s'", asrResourceID)
		
		volcConfig := &volcengine.Config{
			Provider:      config.Provider,
			AppID:         config.AppID,
			AccessToken:   config.SecretKey,
			ASRResourceID: asrResourceID,
			ASRModel:      config.ASRModel,
			ASRLanguage:   config.ASRLanguage,
			Proxy:         config.Options["proxy"],
			DNSServers:    config.Options["dns_servers"],
			APIIP:         config.Options["api_ip"],
			Options:       config.Options,
		}
		impl, err := volcengine.NewVolcengineASR(volcConfig)
		if err != nil {
			return nil, err
		}
		return &volcengineASRAdapter{impl: impl}, nil
	})
	
	manager.RegisterTTSProvider("volcengine", func(config *Config) (TTSProvider, error) {
		ttsResourceID := config.Options["tts_resource_id"]
		log.Printf("🔍 从 Options 获取 TTS ResourceID: '%s'", ttsResourceID)
		
		volcConfig := &volcengine.Config{
			Provider:      config.Provider,
			AppID:         config.AppID,
			AccessToken:   config.SecretKey,
			TTSResourceID: ttsResourceID,
			TTSVoice:      config.TTSVoice,
			TTSSpeed:      config.TTSSpeed,
			TTSVolume:     config.TTSVolume,
			TTSFormat:     config.Options["format"],
		}
		impl, err := volcengine.NewVolcengineTTS(volcConfig)
		if err != nil {
			return nil, err
		}
		return &volcengineTTSAdapter{impl: impl}, nil
	})
}

// tencentASRAdapter 腾讯云 ASR 适配器
type tencentASRAdapter struct {
	impl *tencent.TencentASR
}

func (a *tencentASRAdapter) GetName() string {
	return a.impl.GetName()
}

func (a *tencentASRAdapter) RecognizeStream(ctx context.Context, audioStream <-chan []byte, format AudioFormat) (<-chan RecognitionResult, <-chan error) {
	tencentFormat := tencent.AudioFormat{
		SampleRate: format.SampleRate,
		Channels:   format.Channels,
		BitDepth:   format.BitDepth,
		Encoding:   format.Encoding,
	}
	
	resultChan, errorChan := a.impl.RecognizeStream(ctx, audioStream, tencentFormat)
	
	outResultChan := make(chan RecognitionResult, 10)
	go func() {
		defer close(outResultChan)
		for result := range resultChan {
			outResultChan <- RecognitionResult{
				Text:       result.Text,
				IsFinal:    result.IsFinal,
				Confidence: result.Confidence,
			}
		}
	}()
	
	return outResultChan, errorChan
}

func (a *tencentASRAdapter) Recognize(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	tencentFormat := tencent.AudioFormat{
		SampleRate: format.SampleRate,
		Channels:   format.Channels,
		BitDepth:   format.BitDepth,
		Encoding:   format.Encoding,
	}
	
	return a.impl.Recognize(ctx, audioData, tencentFormat)
}

func (a *tencentASRAdapter) Close() error {
	return a.impl.Close()
}

// tencentTTSAdapter 腾讯云 TTS 适配器
type tencentTTSAdapter struct {
	impl *tencent.TencentTTS
}

func (t *tencentTTSAdapter) GetName() string {
	return t.impl.GetName()
}

func (t *tencentTTSAdapter) SynthesizeStream(ctx context.Context, text string) (<-chan []byte, <-chan error, AudioFormat) {
	audioChan, errorChan, tencentFormat := t.impl.SynthesizeStream(ctx, text)
	
	format := AudioFormat{
		SampleRate: tencentFormat.SampleRate,
		Channels:   tencentFormat.Channels,
		BitDepth:   tencentFormat.BitDepth,
		Encoding:   tencentFormat.Encoding,
	}
	
	return audioChan, errorChan, format
}

func (t *tencentTTSAdapter) Synthesize(ctx context.Context, text string) ([]byte, AudioFormat, error) {
	audioData, tencentFormat, err := t.impl.Synthesize(ctx, text)
	
	format := AudioFormat{
		SampleRate: tencentFormat.SampleRate,
		Channels:   tencentFormat.Channels,
		BitDepth:   tencentFormat.BitDepth,
		Encoding:   tencentFormat.Encoding,
	}
	
	return audioData, format, err
}

func (t *tencentTTSAdapter) Close() error {
	return t.impl.Close()
}

// volcengineASRAdapter 火山引擎 ASR 适配器
type volcengineASRAdapter struct {
	impl *volcengine.VolcengineASR
}

func (a *volcengineASRAdapter) GetName() string {
	return a.impl.GetName()
}

func (a *volcengineASRAdapter) RecognizeStream(ctx context.Context, audioStream <-chan []byte, format AudioFormat) (<-chan RecognitionResult, <-chan error) {
	volcFormat := volcengine.AudioFormat{
		SampleRate: format.SampleRate,
		Channels:   format.Channels,
		BitDepth:   format.BitDepth,
		Encoding:   format.Encoding,
	}
	
	resultChan, errorChan := a.impl.RecognizeStream(ctx, audioStream, volcFormat)
	
	outResultChan := make(chan RecognitionResult, 10)
	go func() {
		defer close(outResultChan)
		for result := range resultChan {
			outResultChan <- RecognitionResult{
				Text:       result.Text,
				IsFinal:    result.IsFinal,
				Confidence: result.Confidence,
			}
		}
	}()
	
	return outResultChan, errorChan
}

func (a *volcengineASRAdapter) Recognize(ctx context.Context, audioData []byte, format AudioFormat) (string, error) {
	volcFormat := volcengine.AudioFormat{
		SampleRate: format.SampleRate,
		Channels:   format.Channels,
		BitDepth:   format.BitDepth,
		Encoding:   format.Encoding,
	}
	
	return a.impl.Recognize(ctx, audioData, volcFormat)
}

func (a *volcengineASRAdapter) Close() error {
	return a.impl.Close()
}

// volcengineTTSAdapter 火山引擎 TTS 适配器
type volcengineTTSAdapter struct {
	impl *volcengine.VolcengineTTS
}

func (t *volcengineTTSAdapter) GetName() string {
	return t.impl.GetName()
}

func (t *volcengineTTSAdapter) SynthesizeStream(ctx context.Context, text string) (<-chan []byte, <-chan error, AudioFormat) {
	audioChan, errorChan, volcFormat := t.impl.SynthesizeStream(ctx, text)
	
	format := AudioFormat{
		SampleRate: volcFormat.SampleRate,
		Channels:   volcFormat.Channels,
		BitDepth:   volcFormat.BitDepth,
		Encoding:   volcFormat.Encoding,
	}
	
	return audioChan, errorChan, format
}

func (t *volcengineTTSAdapter) Synthesize(ctx context.Context, text string) ([]byte, AudioFormat, error) {
	audioData, volcFormat, err := t.impl.Synthesize(ctx, text)
	
	format := AudioFormat{
		SampleRate: volcFormat.SampleRate,
		Channels:   volcFormat.Channels,
		BitDepth:   volcFormat.BitDepth,
		Encoding:   volcFormat.Encoding,
	}
	
	return audioData, format, err
}

func (t *volcengineTTSAdapter) Close() error {
	return t.impl.Close()
}

