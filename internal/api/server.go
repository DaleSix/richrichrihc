// Package api 为 OpenClaw / ClawBot 等外部通道提供 HTTP 接入。
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// ChatHandler 处理入站聊天消息（由 session.Router 实现）。
type ChatHandler interface {
	Handle(ctx context.Context, sender, content string, fromGroup bool) string
}

// Config 是 ClawBot 接入用的 HTTP API 配置。
type Config struct {
	Listen   string
	APIToken string
}

// Server 暴露 OpenAI 兼容接口，供 OpenClaw 微信插件将对话路由到 Stock Agent。
type Server struct {
	cfg     Config
	handler ChatHandler
}

// NewServer 构造 API 服务。
func NewServer(cfg Config, handler ChatHandler) *Server {
	return &Server{cfg: cfg, handler: handler}
}

// ListenAndServe 启动 HTTP 服务；ctx 取消时优雅关闭。
func (s *Server) ListenAndServe(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("POST /v1/chat/completions", s.handleChatCompletions)
	mux.HandleFunc("POST /v1/stock/chat", s.handleStockChat)

	srv := &http.Server{
		Addr:              s.cfg.Listen,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		WriteTimeout:      5 * time.Minute,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("[clawbot] HTTP API 监听 %s (OpenClaw 请配置 baseUrl=http://%s/v1)", s.cfg.Listen, s.cfg.Listen)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) authorize(r *http.Request) bool {
	token := strings.TrimSpace(s.cfg.APIToken)
	if token == "" {
		return true
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ") == token
	}
	return r.Header.Get("X-Stock-Agent-Token") == token
}

func (s *Server) unauthorized(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnauthorized, errorResponse{Error: errorBody{
		Message: "invalid or missing API token",
		Type:    "invalid_request_error",
	}})
}

// chatCompletionRequest 兼容 OpenClaw 发出的 OpenAI Chat Completions 请求（含 tools、多模态 content）。
type chatCompletionRequest struct {
	Model    string          `json:"model"`
	Messages []chatMessage   `json:"messages"`
	Stream   *bool           `json:"stream,omitempty"`
	User     string          `json:"user,omitempty"`
	Tools    json.RawMessage `json:"tools,omitempty"`
}

type chatMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content,omitempty"`
}

type chatCompletionResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"`
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []chatCompletionChoice `json:"choices"`
	Usage   usageInfo              `json:"usage"`
}

type usageInfo struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type chatCompletionChoice struct {
	Index        int         `json:"index"`
	Message      replyMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type replyMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Message string `json:"message"`
	Type    string `json:"type"`
}

type stockChatRequest struct {
	Message   string `json:"message"`
	Sender    string `json:"sender"`
	FromGroup bool   `json:"from_group"`
}

type stockChatResponse struct {
	Reply string `json:"reply"`
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authorize(r) {
		s.unauthorized(w)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: errorBody{
			Message: "read body failed",
			Type:    "invalid_request_error",
		}})
		return
	}

	var req chatCompletionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		log.Printf("[clawbot] chat completions decode error: %v body=%s", err, truncate(string(body), 512))
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: errorBody{
			Message: "invalid JSON body",
			Type:    "invalid_request_error",
		}})
		return
	}
	prompt, sender := extractUserPrompt(req.Messages, req.User)
	if strings.TrimSpace(prompt) == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: errorBody{
			Message: "messages must contain a user message",
			Type:    "invalid_request_error",
		}})
		return
	}

	reply := s.handler.Handle(r.Context(), sender, prompt, false)
	model := req.Model
	if model == "" {
		model = "stock-agent"
	}

	if req.Stream != nil && *req.Stream {
		s.writeStreamResponse(w, model, reply)
		return
	}

	writeJSON(w, http.StatusOK, chatCompletionResponse{
		ID:      fmt.Sprintf("chatcmpl-%d", time.Now().Unix()),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   model,
		Choices: []chatCompletionChoice{{
			Index: 0,
			Message: replyMessage{
				Role:    "assistant",
				Content: reply,
			},
			FinishReason: "stop",
		}},
		Usage: usageInfo{
			PromptTokens:     len(prompt) / 4,
			CompletionTokens: len(reply) / 4,
			TotalTokens:      (len(prompt) + len(reply)) / 4,
		},
	})
}

func (s *Server) handleStockChat(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(r) {
		s.unauthorized(w)
		return
	}
	var req stockChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: errorBody{
			Message: "invalid JSON body",
			Type:    "invalid_request_error",
		}})
		return
	}
	sender := strings.TrimSpace(req.Sender)
	if sender == "" {
		sender = "wechat-user"
	}
	reply := s.handler.Handle(r.Context(), sender, strings.TrimSpace(req.Message), req.FromGroup)
	writeJSON(w, http.StatusOK, stockChatResponse{Reply: reply})
}

func extractUserPrompt(messages []chatMessage, user string) (prompt, sender string) {
	sender = strings.TrimSpace(user)
	if sender == "" {
		sender = "wechat-user"
	}
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if !strings.EqualFold(m.Role, "user") {
			continue
		}
		text := parseMessageContent(m.Content)
		if strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text), sender
		}
	}
	return "", sender
}

// parseMessageContent 支持 OpenAI 字符串 content 与 OpenClaw 多模态数组 content。
func parseMessageContent(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, p := range parts {
			if strings.EqualFold(p.Type, "text") && p.Text != "" {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return strings.TrimSpace(string(raw))
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

type streamChunkResponse struct {
	ID      string              `json:"id"`
	Object  string              `json:"object"`
	Created int64               `json:"created"`
	Model   string              `json:"model"`
	Choices []streamChunkChoice `json:"choices"`
}

type streamChunkChoice struct {
	Index        int               `json:"index"`
	Delta        streamDelta       `json:"delta"`
	FinishReason *string           `json:"finish_reason"`
}

type streamDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

// writeStreamResponse 返回 OpenAI 兼容的 SSE（OpenClaw 微信通道默认 stream=true）。
func (s *Server) writeStreamResponse(w http.ResponseWriter, model, reply string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusOK, chatCompletionResponse{
			ID:      fmt.Sprintf("chatcmpl-%d", time.Now().Unix()),
			Object:  "chat.completion",
			Created: time.Now().Unix(),
			Model:   model,
			Choices: []chatCompletionChoice{{
				Index:        0,
				Message:      replyMessage{Role: "assistant", Content: reply},
				FinishReason: "stop",
			}},
		})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	id := fmt.Sprintf("chatcmpl-%d", time.Now().Unix())
	created := time.Now().Unix()

	writeSSEChunk(w, flusher, streamChunkResponse{
		ID: id, Object: "chat.completion.chunk", Created: created, Model: model,
		Choices: []streamChunkChoice{{
			Index: 0, Delta: streamDelta{Role: "assistant"}, FinishReason: nil,
		}},
	})
	writeSSEChunk(w, flusher, streamChunkResponse{
		ID: id, Object: "chat.completion.chunk", Created: created, Model: model,
		Choices: []streamChunkChoice{{
			Index: 0, Delta: streamDelta{Content: reply}, FinishReason: nil,
		}},
	})
	stop := "stop"
	writeSSEChunk(w, flusher, streamChunkResponse{
		ID: id, Object: "chat.completion.chunk", Created: created, Model: model,
		Choices: []streamChunkChoice{{
			Index: 0, Delta: streamDelta{}, FinishReason: &stop,
		}},
	})
	_, _ = fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()
}

func writeSSEChunk(w http.ResponseWriter, flusher http.Flusher, chunk streamChunkResponse) {
	data, _ := json.Marshal(chunk)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
