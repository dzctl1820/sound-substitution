package voiceclone

import (
	"fmt"
	"log"
	"os"
	"testing"
	"time"
)

// 这些测试需要真实的 AppID 和 Token
// 运行前请设置环境变量或修改下面的值

const (
	testAppID      = "your_app_id"
	testToken      = "your_access_token"
	testSpeakerID  = "S_test001"
	testAudioFile  = "../recordings/test_voice.wav"
)

// TestUploadAndTrain 测试上传和训练
func TestUploadAndTrain(t *testing.T) {
	if testAppID == "your_app_id" {
		t.Skip("请先配置 testAppID 和 testToken")
	}
	
	config := &Config{
		AppID:      testAppID,
		Token:      testToken,
		ResourceID: ResourceICL20,
		ModelType:  ModelTypeICL20,
	}
	
	manager := NewManager(config)
	
	// 加载音频
	audioData, err := LoadAudioFile(testAudioFile)
	if err != nil {
		t.Fatalf("加载音频失败: %v", err)
	}
	
	// 上传训练
	resp, err := manager.UploadAndTrain(testSpeakerID, audioData, LangChinese)
	if err != nil {
		t.Fatalf("上传训练失败: %v", err)
	}
	
	t.Logf("训练已开始: %s", resp.SpeakerID)
}

// TestQueryStatus 测试查询状态
func TestQueryStatus(t *testing.T) {
	if testAppID == "your_app_id" {
		t.Skip("请先配置 testAppID 和 testToken")
	}
	
	config := &Config{
		AppID:      testAppID,
		Token:      testToken,
		ResourceID: ResourceICL20,
		ModelType:  ModelTypeICL20,
	}
	
	manager := NewManager(config)
	
	status, err := manager.CheckStatus(testSpeakerID)
	if err != nil {
		t.Fatalf("查询状态失败: %v", err)
	}
	
	t.Logf("状态: %s (%d)", GetStatusString(status.Status), status.Status)
	t.Logf("创建时间: %s", time.UnixMilli(status.CreateTime).Format("2006-01-02 15:04:05"))
	t.Logf("版本: %s", status.Version)
	
	if status.DemoAudio != "" {
		t.Logf("试听链接: %s", status.DemoAudio)
	}
}

// TestWaitForCompletion 测试等待训练完成
func TestWaitForCompletion(t *testing.T) {
	if testAppID == "your_app_id" {
		t.Skip("请先配置 testAppID 和 testToken")
	}
	
	config := &Config{
		AppID:      testAppID,
		Token:      testToken,
		ResourceID: ResourceICL20,
		ModelType:  ModelTypeICL20,
	}
	
	manager := NewManager(config)
	
	// 设置超时时间
	client := manager.GetClient()
	status, err := client.WaitForTraining(testSpeakerID, 10*time.Minute)
	if err != nil {
		t.Fatalf("等待训练失败: %v", err)
	}
	
	t.Logf("训练完成！状态: %s", GetStatusString(status.Status))
}

// TestIsReady 测试检查音色是否可用
func TestIsReady(t *testing.T) {
	if testAppID == "your_app_id" {
		t.Skip("请先配置 testAppID 和 testToken")
	}
	
	config := &Config{
		AppID:      testAppID,
		Token:      testToken,
		ResourceID: ResourceICL20,
		ModelType:  ModelTypeICL20,
	}
	
	manager := NewManager(config)
	
	ready, err := manager.IsReady(testSpeakerID)
	if err != nil {
		t.Fatalf("检查失败: %v", err)
	}
	
	if ready {
		t.Log("✓ 音色已准备好，可以使用")
	} else {
		t.Log("✗ 音色尚未准备好")
	}
}

// TestConvertAudio 测试音频转换
func TestConvertAudio(t *testing.T) {
	// 测试 PCM 转 WAV
	pcmData := make([]byte, 8000) // 1秒的 8kHz PCM
	wavData, err := ConvertToWAV(pcmData, 8000, 1, 16)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	
	t.Logf("PCM 大小: %d 字节", len(pcmData))
	t.Logf("WAV 大小: %d 字节", len(wavData))
	
	// 检查 WAV 头
	if string(wavData[0:4]) != "RIFF" {
		t.Error("WAV 头不正确")
	}
}

// ExampleManager_UploadAndTrain 示例：上传并训练音色
func ExampleManager_UploadAndTrain() {
	config := &Config{
		AppID:      "your_app_id",
		Token:      "your_access_token",
		ResourceID: ResourceICL20,
		ModelType:  ModelTypeICL20,
	}
	
	manager := NewManager(config)
	
	// 加载音频文件
	audioData, err := LoadAudioFile("voice_sample.wav")
	if err != nil {
		log.Fatal(err)
	}
	
	// 上传训练
	resp, err := manager.UploadAndTrain("S_test001", audioData, LangChinese)
	if err != nil {
		log.Fatal(err)
	}
	
	fmt.Printf("训练已开始: %s\n", resp.SpeakerID)
}

// ExampleManager_CheckStatus 示例：查询训练状态
func ExampleManager_CheckStatus() {
	config := &Config{
		AppID:      "your_app_id",
		Token:      "your_access_token",
		ResourceID: ResourceICL20,
		ModelType:  ModelTypeICL20,
	}
	
	manager := NewManager(config)
	
	status, err := manager.CheckStatus("S_test001")
	if err != nil {
		log.Fatal(err)
	}
	
	fmt.Printf("状态: %s\n", GetStatusString(status.Status))
	fmt.Printf("版本: %s\n", status.Version)
}

// ExampleConvertRecordingToWAV 示例：转换录音文件
func ExampleConvertRecordingToWAV() {
	// 将录音文件转换为适合训练的格式
	wavData, err := ConvertRecordingToWAV("recording.wav", 24000)
	if err != nil {
		log.Fatal(err)
	}
	
	// 保存转换后的文件
	err = SaveWAVFile("converted.wav", wavData)
	if err != nil {
		log.Fatal(err)
	}
	
	fmt.Printf("转换完成，大小: %d 字节\n", len(wavData))
}

// 完整工作流程示例
func ExampleCompleteWorkflow() {
	// 1. 创建配置
	config := &Config{
		AppID:      os.Getenv("VOLCENGINE_APP_ID"),
		Token:      os.Getenv("VOLCENGINE_ACCESS_TOKEN"),
		ResourceID: ResourceICL20,
		ModelType:  ModelTypeICL20,
	}
	
	manager := NewManager(config)
	speakerID := "S_test001"
	
	// 2. 加载并转换音频
	audioData, err := ConvertRecordingToWAV("recordings/my_voice.wav", 24000)
	if err != nil {
		log.Fatal(err)
	}
	
	// 3. 上传训练
	fmt.Println("正在上传音频...")
	resp, err := manager.UploadAndTrain(speakerID, audioData, LangChinese)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("✓ 上传成功: %s\n", resp.SpeakerID)
	
	// 4. 等待训练完成
	fmt.Println("等待训练完成...")
	status, err := manager.WaitForCompletion(speakerID)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("✓ 训练完成！状态: %s\n", GetStatusString(status.Status))
	
	// 5. 检查是否可用
	ready, err := manager.IsReady(speakerID)
	if err != nil {
		log.Fatal(err)
	}
	
	if ready {
		fmt.Println("✓ 音色已准备好，可以在 TTS 中使用")
		fmt.Printf("  在 .env 中设置: VOLCENGINE_TTS_VOICE=%s\n", speakerID)
	}
}
