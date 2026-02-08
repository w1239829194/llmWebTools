package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"llmWebTools/internal/config"
)

const maxUploadSize = 20 * 1024 * 1024 // 20MB

// 允许上传的文件扩展名
var allowedExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".bmp": true, ".svg": true,
	".txt": true, ".md": true, ".csv": true, ".json": true, ".xml": true, ".yaml": true, ".yml": true,
	".log": true, ".ini": true, ".toml": true, ".conf": true,
	".js": true, ".ts": true, ".py": true, ".go": true, ".java": true, ".rs": true,
	".c": true, ".cpp": true, ".h": true, ".hpp": true, ".cs": true,
	".html": true, ".css": true, ".scss": true, ".less": true, ".vue": true, ".jsx": true, ".tsx": true,
	".sh": true, ".bat": true, ".ps1": true,
	".sql": true, ".graphql": true, ".proto": true,
	".pdf": true, ".doc": true, ".docx": true,
}

// FileMeta 文件元数据
type FileMeta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	Ext  string `json:"ext"`
}

// RegisterFileRoutes 注册文件上传/下载路由
func RegisterFileRoutes(r chi.Router) {
	r.Post("/files/upload", handleFileUpload)
	r.Get("/files/{id}", handleFileServe)
	r.Get("/files", handleFileList)
	r.Delete("/files/{id}", handleFileDelete)
}

func uploadsDir() string {
	cfg := config.Get()
	return filepath.Join(cfg.DataDir, "uploads")
}

// handleFileUpload POST /api/files/upload
func handleFileUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize+1024) // 留余量给 multipart 开销

	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		JSONBadRequest(w, "file too large (max 20MB)")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		JSONBadRequest(w, "no file provided")
		return
	}
	defer file.Close()

	// 检测 Content-Type
	contentType := header.Header.Get("Content-Type")
	if contentType == "" || contentType == "application/octet-stream" {
		buf := make([]byte, 512)
		n, _ := file.Read(buf)
		contentType = http.DetectContentType(buf[:n])
		file.Seek(0, 0)
	}

	// 扩展名白名单校验
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext == "" || !allowedExtensions[ext] {
		if ext == "" {
			JSONBadRequest(w, "file must have an extension")
		} else {
			JSONBadRequest(w, fmt.Sprintf("file type '%s' not allowed", ext))
		}
		return
	}

	// 生成文件 ID
	idBytes := make([]byte, 16)
	rand.Read(idBytes)
	id := hex.EncodeToString(idBytes)
	if ext == "" {
		// 根据 MIME type 推断扩展名
		switch {
		case strings.HasPrefix(contentType, "image/jpeg"):
			ext = ".jpg"
		case strings.HasPrefix(contentType, "image/png"):
			ext = ".png"
		case strings.HasPrefix(contentType, "image/gif"):
			ext = ".gif"
		case strings.HasPrefix(contentType, "image/webp"):
			ext = ".webp"
		case strings.HasPrefix(contentType, "text/plain"):
			ext = ".txt"
		default:
			ext = ".bin"
		}
	}

	// 确保上传目录存在
	dir := uploadsDir()
	os.MkdirAll(dir, 0755)

	// 保存文件
	filePath := filepath.Join(dir, id+ext)
	dst, err := os.Create(filePath)
	if err != nil {
		JSONInternalError(w, "failed to save file")
		return
	}
	defer dst.Close()

	size, err := io.Copy(dst, file)
	if err != nil {
		os.Remove(filePath)
		JSONInternalError(w, "failed to write file")
		return
	}

	// 保存元数据
	meta := FileMeta{
		ID:   id,
		Name: header.Filename,
		Type: contentType,
		Size: size,
		Ext:  ext,
	}

	metaPath := filepath.Join(dir, id+".json")
	metaData, _ := json.MarshalIndent(meta, "", "  ")
	os.WriteFile(metaPath, metaData, 0644)

	JSONOk(w, meta)
}

// handleFileServe GET /api/files/{id}
func handleFileServe(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	// 安全校验: 只允许十六进制字符
	for _, c := range id {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			JSONBadRequest(w, "invalid file id")
			return
		}
	}

	dir := uploadsDir()

	// 读取元数据
	metaPath := filepath.Join(dir, id+".json")
	metaData, err := os.ReadFile(metaPath)
	if err != nil {
		JSONNotFound(w, "file not found")
		return
	}

	var meta FileMeta
	if err := json.Unmarshal(metaData, &meta); err != nil {
		JSONInternalError(w, "corrupted file metadata")
		return
	}

	// 提供文件
	filePath := filepath.Join(dir, id+meta.Ext)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		JSONNotFound(w, "file not found")
		return
	}

	w.Header().Set("Content-Type", meta.Type)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, meta.Name))

	// 图片和文本: 允许缓存
	if strings.HasPrefix(meta.Type, "image/") || strings.HasPrefix(meta.Type, "text/") {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}

	http.ServeFile(w, r, filePath)
}

// handleFileList GET /api/files — 列出所有已上传文件
func handleFileList(w http.ResponseWriter, _ *http.Request) {
	dir := uploadsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		JSONOk(w, []interface{}{})
		return
	}

	var files []FileMeta
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var meta FileMeta
		if json.Unmarshal(data, &meta) == nil {
			files = append(files, meta)
		}
	}

	JSONOk(w, files)
}

// handleFileDelete DELETE /api/files/{id} — 删除文件
func handleFileDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	for _, c := range id {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			JSONBadRequest(w, "invalid file id")
			return
		}
	}

	dir := uploadsDir()

	// 读元数据获取扩展名
	metaPath := filepath.Join(dir, id+".json")
	metaData, err := os.ReadFile(metaPath)
	if err != nil {
		JSONNotFound(w, "file not found")
		return
	}

	var meta FileMeta
	json.Unmarshal(metaData, &meta)

	// 删除文件和元数据
	os.Remove(filepath.Join(dir, id+meta.Ext))
	os.Remove(metaPath)

	JSONOk(w, map[string]string{"id": id})
}
