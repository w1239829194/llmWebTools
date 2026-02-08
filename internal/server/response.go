package server

import (
	"encoding/json"
	"net/http"
)

// APIResponse 统一 JSON 响应格式
type APIResponse struct {
	Code    int         `json:"code"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message"`
}

// JSON 发送成功响应
func JSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Code:    0,
		Data:    data,
		Message: "ok",
	})
}

// JSONOk 发送 200 成功响应
func JSONOk(w http.ResponseWriter, data interface{}) {
	JSON(w, http.StatusOK, data)
}

// JSONCreated 发送 201 创建成功响应
func JSONCreated(w http.ResponseWriter, data interface{}) {
	JSON(w, http.StatusCreated, data)
}

// JSONError 发送错误响应
func JSONError(w http.ResponseWriter, status int, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(APIResponse{
		Code:    code,
		Message: message,
	})
}

// JSONBadRequest 发送 400 错误
func JSONBadRequest(w http.ResponseWriter, message string) {
	JSONError(w, http.StatusBadRequest, 400, message)
}

// JSONUnauthorized 发送 401 错误
func JSONUnauthorized(w http.ResponseWriter, message string) {
	JSONError(w, http.StatusUnauthorized, 401, message)
}

// JSONForbidden 发送 403 错误
func JSONForbidden(w http.ResponseWriter, message string) {
	JSONError(w, http.StatusForbidden, 403, message)
}

// JSONNotFound 发送 404 错误
func JSONNotFound(w http.ResponseWriter, message string) {
	JSONError(w, http.StatusNotFound, 404, message)
}

// JSONTooManyRequests 发送 429 错误
func JSONTooManyRequests(w http.ResponseWriter, message string) {
	JSONError(w, http.StatusTooManyRequests, 429, message)
}

// JSONInternalError 发送 500 错误
func JSONInternalError(w http.ResponseWriter, message string) {
	JSONError(w, http.StatusInternalServerError, 500, message)
}
