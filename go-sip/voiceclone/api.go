package voiceclone

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// API HTTP API 处理器
type API struct {
	manager *Manager
}

// NewAPI 创建 API 处理器
func NewAPI(manager *Manager) *API {
	return &API{
		manager: manager,
	}
}

// RegisterRoutes 注册路由
func (api *API) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/voiceclone/upload", api.handleUpload)
	mux.HandleFunc("/api/voiceclone/status", api.handleStatus)
	mux.HandleFunc("/api/voiceclone/check", api.handleCheck)
	
	log.Println("✓ 音色克隆 API 路由已注册:")
	log.Println("  POST /api/voiceclone/upload  - 上传音频训练音色")
	log.Println("  GET  /api/voiceclone/status  - 查询训练状态")
	log.Println("  GET  /api/voiceclone/check   - 检查音色是否可用")
}

// UploadRequest 上传请求
type UploadRequest struct {
	SpeakerID string `json:"speaker_id"` // 必填
	Language  int    `json:"language"`   // 0=中文, 1=英文
	AudioFile string `json:"audio_file"` // 音频文件路径（可选，与 audio_data 二选一）
}

// UploadResponse 上传响应
type UploadResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	SpeakerID string `json:"speaker_id,omitempty"`
	Status    string `json:"status,omitempty"`
}

// StatusRequest 状态查询请求
type StatusRequest struct {
	SpeakerID string `json:"speaker_id"`
}

// StatusResponseAPI 状态查询响应
type StatusResponseAPI struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	SpeakerID  string `json:"speaker_id,omitempty"`
	Status     string `json:"status,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
	CreateTime string `json:"create_time,omitempty"`
	Version    string `json:"version,omitempty"`
	DemoAudio  string `json:"demo_audio,omitempty"`
}

// handleUpload 处理上传请求
func (api *API) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	// 解析请求
	var req UploadRequest
	
	// 检查是否是 multipart/form-data
	contentType := r.Header.Get("Content-Type")
	if len(contentType) > 19 && contentType[:19] == "multipart/form-data" {
		// 处理文件上传
		if err := r.ParseMultipartForm(10 << 20); err != nil { // 10MB
			respondError(w, "解析表单失败: "+err.Error())
			return
		}
		
		req.SpeakerID = r.FormValue("speaker_id")
		if req.SpeakerID == "" {
			respondError(w, "speaker_id 不能为空")
			return
		}
		
		// 解析 language
		if lang := r.FormValue("language"); lang != "" {
			fmt.Sscanf(lang, "%d", &req.Language)
		}
		
		// 获取上传的文件
		file, header, err := r.FormFile("audio")
		if err != nil {
			respondError(w, "获取音频文件失败: "+err.Error())
			return
		}
		defer file.Close()
		
		// 读取文件数据
		audioData, err := io.ReadAll(file)
		if err != nil {
			respondError(w, "读取音频数据失败: "+err.Error())
			return
		}
		
		log.Printf("📤 收到音频上传: %s (大小: %d 字节)", header.Filename, len(audioData))
		
		// 转换为 WAV 格式
		wavData, err := ConvertToWAV(audioData, 24000, 1, 16)
		if err != nil {
			respondError(w, "转换音频格式失败: "+err.Error())
			return
		}
		
		// 上传训练
		result, err := api.manager.UploadAndTrain(req.SpeakerID, wavData, req.Language)
		if err != nil {
			respondError(w, "上传训练失败: "+err.Error())
			return
		}
		
		respondSuccess(w, UploadResponse{
			Success:   true,
			Message:   result.Message,
			SpeakerID: result.SpeakerID,
			Status:    result.Status,
		})
		return
	}
	
	// JSON 请求
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, "解析请求失败: "+err.Error())
		return
	}
	
	if req.SpeakerID == "" {
		respondError(w, "speaker_id 不能为空")
		return
	}
	
	// 从文件路径加载音频
	if req.AudioFile == "" {
		respondError(w, "audio_file 不能为空")
		return
	}
	
	// 检查文件是否存在
	if _, err := os.Stat(req.AudioFile); os.IsNotExist(err) {
		respondError(w, "音频文件不存在: "+req.AudioFile)
		return
	}
	
	// 转换为适合训练的格式
	wavData, err := ConvertRecordingToWAV(req.AudioFile, 24000)
	if err != nil {
		respondError(w, "转换音频格式失败: "+err.Error())
		return
	}
	
	log.Printf("📤 上传音频训练: SpeakerID=%s, 文件=%s, 大小=%d 字节", 
		req.SpeakerID, filepath.Base(req.AudioFile), len(wavData))
	
	// 上传训练
	result, err := api.manager.UploadAndTrain(req.SpeakerID, wavData, req.Language)
	if err != nil {
		respondError(w, "上传训练失败: "+err.Error())
		return
	}
	
	respondSuccess(w, UploadResponse{
		Success:   true,
		Message:   result.Message,
		SpeakerID: result.SpeakerID,
		Status:    result.Status,
	})
}

// handleStatus 处理状态查询
func (api *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	var speakerID string
	
	if r.Method == http.MethodGet {
		speakerID = r.URL.Query().Get("speaker_id")
	} else {
		var req StatusRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			respondError(w, "解析请求失败: "+err.Error())
			return
		}
		speakerID = req.SpeakerID
	}
	
	if speakerID == "" {
		respondError(w, "speaker_id 不能为空")
		return
	}
	
	// 查询状态
	status, err := api.manager.CheckStatus(speakerID)
	if err != nil {
		respondError(w, "查询状态失败: "+err.Error())
		return
	}
	
	createTime := time.UnixMilli(status.CreateTime).Format("2006-01-02 15:04:05")
	
	respondSuccess(w, StatusResponseAPI{
		Success:    true,
		Message:    "查询成功",
		SpeakerID:  status.SpeakerID,
		Status:     status.StatusText,
		StatusCode: status.Status,
		CreateTime: createTime,
		Version:    status.Version,
		DemoAudio:  status.DemoAudio,
	})
}

// handleCheck 处理可用性检查
func (api *API) handleCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	
	speakerID := r.URL.Query().Get("speaker_id")
	if speakerID == "" {
		respondError(w, "speaker_id 不能为空")
		return
	}
	
	// 检查是否可用
	ready, err := api.manager.IsReady(speakerID)
	if err != nil {
		respondError(w, "检查失败: "+err.Error())
		return
	}
	
	status := "not_ready"
	message := "音色尚未准备好"
	if ready {
		status = "ready"
		message = "音色已准备好，可以使用"
	}
	
	respondSuccess(w, map[string]interface{}{
		"success":    true,
		"message":    message,
		"speaker_id": speakerID,
		"ready":      ready,
		"status":     status,
	})
}

// 辅助函数

func respondSuccess(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func respondError(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
	})
}
