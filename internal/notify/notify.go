// Package notify 提供消息推送接口的抽象。
package notify

import "context"

// MessageKind 区分不同类型的消息便于格式化与路由。
type MessageKind string

const (
	KindInfo      MessageKind = "info"
	KindAnalysis  MessageKind = "analysis"
	KindSignal    MessageKind = "signal"
	KindAlert     MessageKind = "alert"
)

// Notifier 是统一的消息推送接口。
type Notifier interface {
	Send(ctx context.Context, kind MessageKind, title, content string) error
}

// Multi 将一条消息发送给多个 Notifier，遇到错误也继续尝试。
type Multi struct {
	Notifiers []Notifier
}

func (m Multi) Send(ctx context.Context, kind MessageKind, title, content string) error {
	var firstErr error
	for _, n := range m.Notifiers {
		if n == nil {
			continue
		}
		if err := n.Send(ctx, kind, title, content); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Noop 是一个无操作的 Notifier，便于在未配置消息通道时使用。
type Noop struct{}

func (Noop) Send(context.Context, MessageKind, string, string) error { return nil }
