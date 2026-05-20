package wechat

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/eatmoreapple/openwechat"

	"github.com/richrichrihc/stock-agent/internal/notify"
)

// MessageHandler 处理收到的微信文本消息，并返回需要回复的文本。
// 返回空字符串则表示不回复。
type MessageHandler func(ctx context.Context, sender, content string, fromGroup bool) string

// Personal 封装基于 openwechat 的个人微信机器人能力。
//
// 注意：网页版微信已被官方限制，部分账号可能无法登录。生产环境建议
// 使用企业微信 webhook (WorkWebhook)。
type Personal struct {
	bot          *openwechat.Bot
	self         *openwechat.Self
	notifyGroups []string
	notifyUsers  []string

	mu     sync.RWMutex
	groups openwechat.Groups
	friends openwechat.Friends
}

// PersonalConfig 个人微信配置。
type PersonalConfig struct {
	HotLoginFile  string
	ListenGroups  []string
	ListenFriends []string
	NotifyGroups  []string
	NotifyUsers   []string
}

// NewPersonal 构造个人微信机器人但不立即登录。
func NewPersonal(cfg PersonalConfig, handler MessageHandler) *Personal {
	p := &Personal{
		notifyGroups: cfg.NotifyGroups,
		notifyUsers:  cfg.NotifyUsers,
	}
	bot := openwechat.DefaultBot(openwechat.Desktop)
	bot.MessageHandler = func(msg *openwechat.Message) {
		p.handleMessage(msg, cfg, handler)
	}
	bot.LoginCallBack = func(_ openwechat.CheckLoginResponse) {
		log.Println("[wechat] 登录成功")
	}
	p.bot = bot
	return p
}

// Start 阻塞式启动个人微信机器人。
func (p *Personal) Start(cfg PersonalConfig) error {
	storage := openwechat.NewJsonFileHotReloadStorage(cfg.HotLoginFile)
	defer storage.Close()
	if err := p.bot.HotLogin(storage, openwechat.NewRetryLoginOption()); err != nil {
		log.Printf("[wechat] 热登录失败 (%v)，回退到扫码登录", err)
		if err := p.bot.Login(); err != nil {
			return fmt.Errorf("scan login: %w", err)
		}
	}
	self, err := p.bot.GetCurrentUser()
	if err != nil {
		return fmt.Errorf("get self: %w", err)
	}
	p.self = self
	groups, _ := self.Groups()
	friends, _ := self.Friends()
	p.mu.Lock()
	p.groups = groups
	p.friends = friends
	p.mu.Unlock()
	log.Printf("[wechat] 加载好友 %d 个、群聊 %d 个", len(friends), len(groups))
	return p.bot.Block()
}

func (p *Personal) handleMessage(msg *openwechat.Message, cfg PersonalConfig, handler MessageHandler) {
	if !msg.IsText() || handler == nil {
		return
	}
	sender, _ := msg.Sender()
	if sender == nil {
		return
	}
	fromGroup := msg.IsSendByGroup()
	if fromGroup {
		group := &openwechat.Group{User: sender}
		if !p.shouldListenGroup(group, cfg.ListenGroups) {
			return
		}
		// 群里只响应 @我 或前缀 /stock
		if !msg.IsAt() && !strings.HasPrefix(strings.TrimSpace(msg.Content), "/stock") {
			return
		}
	} else {
		friend := &openwechat.Friend{User: sender}
		if len(cfg.ListenFriends) > 0 && !p.shouldListenFriend(friend, cfg.ListenFriends) {
			return
		}
	}
	content := strings.TrimSpace(msg.Content)
	content = strings.TrimPrefix(content, "/stock")
	content = strings.TrimSpace(content)
	reply := handler(context.Background(), sender.NickName, content, fromGroup)
	if reply == "" {
		return
	}
	if _, err := msg.ReplyText(reply); err != nil {
		log.Printf("[wechat] reply 失败: %v", err)
	}
}

func (p *Personal) shouldListenGroup(g *openwechat.Group, allow []string) bool {
	if len(allow) == 0 {
		return false
	}
	name := g.NickName
	for _, a := range allow {
		if a == name {
			return true
		}
	}
	return false
}

func (p *Personal) shouldListenFriend(f *openwechat.Friend, allow []string) bool {
	for _, a := range allow {
		if a == f.NickName || a == f.RemarkName {
			return true
		}
	}
	return false
}

// Send 实现 notify.Notifier。
func (p *Personal) Send(ctx context.Context, kind notify.MessageKind, title, content string) error {
	if p == nil || p.self == nil {
		return nil
	}
	body := fmt.Sprintf("%s %s\n\n%s", emojiForKind(kind), title, content)
	p.mu.RLock()
	groups := p.groups
	friends := p.friends
	p.mu.RUnlock()

	var firstErr error
	for _, name := range p.notifyGroups {
		matches := groups.SearchByNickName(1, name)
		if len(matches) == 0 {
			continue
		}
		if _, err := p.self.SendTextToGroup(matches.First(), body); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for _, name := range p.notifyUsers {
		matches := friends.SearchByNickName(1, name)
		if len(matches) == 0 {
			matches = friends.SearchByRemarkName(1, name)
		}
		if len(matches) == 0 {
			continue
		}
		if _, err := p.self.SendTextToFriend(matches.First(), body); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
