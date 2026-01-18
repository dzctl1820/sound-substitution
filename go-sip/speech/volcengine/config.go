package volcengine

// Config 火山引擎配置
type Config struct {
	Provider    string
	AppID       string
	AccessToken string
	
	// ASR 配置
	ASRResourceID string
	ASRModel      string
	ASRLanguage   string
	
	// TTS 配置
	TTSResourceID string
	TTSVoice      string
	TTSSpeed      int
	TTSVolume     int
	TTSFormat     string // mp3, pcm, wav
	
	// 网络配置
	Proxy      string
	DNSServers string
	APIIP      string
	Options    map[string]string // 其他选项
}

// AudioFormat 音频格式
type AudioFormat struct {
	SampleRate int
	Channels   int
	BitDepth   int
	Encoding   string
}
