package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubHandler struct {
	lastSender string
	lastPrompt string
	reply      string
}

func (s *stubHandler) Handle(_ context.Context, sender, content string, _ bool) string {
	s.lastSender = sender
	s.lastPrompt = content
	return s.reply
}

func TestHandleChatCompletions(t *testing.T) {
	stub := &stubHandler{reply: "pong"}
	srv := NewServer(Config{APIToken: "secret"}, stub)

	body := `{"model":"stock-agent","messages":[{"role":"user","content":"help"}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()

	srv.handleChatCompletions(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp chatCompletionResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Choices) == 0 || resp.Choices[0].Message.Content != "pong" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if stub.lastPrompt != "help" {
		t.Fatalf("prompt=%q", stub.lastPrompt)
	}
}

func TestHandleChatCompletions_OpenClawPayload(t *testing.T) {
	stub := &stubHandler{reply: "ok"}
	srv := NewServer(Config{APIToken: "secret"}, stub)

	// OpenClaw 常见：多模态 content 数组 + tools 字段
	body := `{
		"model": "stock-agent/stock-agent",
		"stream": false,
		"user": "wx-user-1",
		"messages": [
			{"role": "system", "content": "你是助手"},
			{"role": "user", "content": [{"type": "text", "text": "你好"}]}
		],
		"tools": [{"type": "function", "function": {"name": "noop", "description": "x"}}]
	}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()

	srv.handleChatCompletions(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastPrompt != "你好" {
		t.Fatalf("prompt=%q", stub.lastPrompt)
	}
	if stub.lastSender != "wx-user-1" {
		t.Fatalf("sender=%q", stub.lastSender)
	}
}

func TestHandleChatCompletions_Unauthorized(t *testing.T) {
	srv := NewServer(Config{APIToken: "secret"}, &stubHandler{reply: "x"})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"messages":[{"role":"user","content":"hi"}]}`))
	rec := httptest.NewRecorder()
	srv.handleChatCompletions(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestParseMessageContent(t *testing.T) {
	text := parseMessageContent(json.RawMessage(`"hello"`))
	if text != "hello" {
		t.Fatalf("string content=%q", text)
	}
	text = parseMessageContent(json.RawMessage(`[{"type":"text","text":"你好"}]`))
	if text != "你好" {
		t.Fatalf("array content=%q", text)
	}
}

func TestHandleChatCompletions_Stream(t *testing.T) {
	stub := &stubHandler{reply: "pong"}
	srv := NewServer(Config{APIToken: "secret"}, stub)

	body := `{"model":"stock-agent","stream":true,"messages":[{"role":"user","content":"help"}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()

	srv.handleChatCompletions(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("content-type=%s", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "pong") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestExtractUserPrompt(t *testing.T) {
	raw, _ := json.Marshal("  analyze 600519  ")
	prompt, sender := extractUserPrompt([]chatMessage{
		{Role: "system", Content: json.RawMessage(`"sys"`)},
		{Role: "user", Content: raw},
	}, "wx-001")
	if prompt != "analyze 600519" || sender != "wx-001" {
		t.Fatalf("got prompt=%q sender=%q", prompt, sender)
	}
}
