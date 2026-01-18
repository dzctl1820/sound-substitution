package tencent

// AudioFormat 音频格式
type AudioFormat struct {
	SampleRate int
	Channels   int
	BitDepth   int
	Encoding   string
}

// RecognitionResult 识别结果
type RecognitionResult struct {
	Text       string
	IsFinal    bool
	Confidence float64
}

// Config 配置
type Config struct {
	Provider    string
	AppID       string
	SecretID    string
	SecretKey   string
	APIKey      string
	ASRModel    string
	ASRLanguage string
	TTSModel    string
	TTSVoice    string
	TTSSpeed    int
	TTSVolume   int
	Options     map[string]string
}
