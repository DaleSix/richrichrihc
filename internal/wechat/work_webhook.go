// Package wechat 提供企业微信群机器人 + 个人微信(openwechat) 两种通道。
package wechat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/richrichrihc/stock-agent/internal/notify"
)

// WorkWebhook 通过企业微信群机器人发送 Markdown 消息。
//
// 文档：https://developer.work.weixin.qq.com/document/path/91770
type WorkWebhook struct {
	URL        string
	HTTPClient *http.Client
}

// NewWorkWebhook 构造企业微信群机器人推送器。
func NewWorkWebhook(url string) *WorkWebhook {
	return &WorkWebhook{
		URL:        url,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// Send 实现 notify.Notifier。
func (w *WorkWebhook) Send(ctx context.Context, kind notify.MessageKind, title, content string) error {
	if w == nil || w.URL == "" {
		return nil
	}
	tag := emojiForKind(kind)
	body := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"content": fmt.Sprintf("%s **%s**\n\n%s\n\n> 来源：stock-agent | %s",
				tag, escapeMarkdown(title), content,
				time.Now().Format("2006-01-02 15:04:05")),
		},
	}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("企业微信 webhook 返回 %d", resp.StatusCode)
	}
	return nil
}

func emojiForKind(k notify.MessageKind) string {
	switch k {
	case notify.KindAnalysis:
		return "[分析]"
	case notify.KindSignal:
		return "[信号]"
	case notify.KindAlert:
		return "[警报]"
	default:
		return "[消息]"
	}
}

func escapeMarkdown(s string) string {
	// 企业微信 Markdown 对部分字符敏感，做最小化转义。
	r := strings.NewReplacer("\u2028", "\n", "\u2029", "\n")
	return r.Replace(s)
}
