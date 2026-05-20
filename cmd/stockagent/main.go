// Command stockagent 是基于 Eino 框架的中国 A 股股票分析 Agent 主入口。
//
// 用法：
//
//	stockagent -config configs/config.yaml             // 启动完整服务（含 web 微信、调度、盯盘）
//	stockagent -config configs/config.yaml -mode once  // 仅运行一次手动分析，便于调试
//	stockagent -config configs/config.yaml -mode ask -prompt "贵州茅台现在能买吗?"
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/richrichrihc/stock-agent/internal/api"
	"github.com/richrichrihc/stock-agent/internal/agent"
	"github.com/richrichrihc/stock-agent/internal/config"
	"github.com/richrichrihc/stock-agent/internal/db"
	"github.com/richrichrihc/stock-agent/internal/market"
	"github.com/richrichrihc/stock-agent/internal/monitor"
	"github.com/richrichrihc/stock-agent/internal/notify"
	"github.com/richrichrihc/stock-agent/internal/repository"
	"github.com/richrichrihc/stock-agent/internal/scheduler"
	"github.com/richrichrihc/stock-agent/internal/session"
	"github.com/richrichrihc/stock-agent/internal/skill"
	"github.com/richrichrihc/stock-agent/internal/wechat"
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "配置文件路径")
	mode := flag.String("mode", "serve", "运行模式: serve | once | ask")
	codes := flag.String("codes", "", "在 once 模式下分析的股票代码，逗号分隔")
	scene := flag.String("scene", "manual", "once 模式的场景")
	prompt := flag.String("prompt", "", "ask 模式的提问")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	loc, err := time.LoadLocation(cfg.App.Timezone)
	if err != nil {
		log.Printf("timezone %s 加载失败，使用本地时区", cfg.App.Timezone)
		loc = time.Local
	}
	time.Local = loc

	gdb, err := db.Open(cfg.Database)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	repo := repository.New(gdb)

	mc := market.NewTencentClient(cfg.Market.HTTPTimeout())

	registry := skill.NewRegistry()
	registry.Register(skill.NewTechnicalSkill())
	registry.Register(skill.NewValuationSkill())
	registry.Register(skill.NewMomentumSkill())
	registry.Register(skill.NewRiskSkill())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	deps := &agent.ToolDeps{Repo: repo, Market: mc, Registry: registry}
	ag, err := agent.New(ctx, cfg.LLM, deps)
	if err != nil {
		log.Fatalf("init agent: %v", err)
	}

	notifier := buildNotifier(cfg, repo, ag, mc, registry)

	switch *mode {
	case "once":
		runOnce(ctx, ag, *codes, *scene)
		return
	case "ask":
		if strings.TrimSpace(*prompt) == "" {
			log.Fatal("ask 模式必须提供 -prompt")
		}
		out, err := ag.Ask(ctx, *prompt)
		if err != nil {
			log.Fatalf("ask: %v", err)
		}
		fmt.Println(out)
		return
	}

	mon := monitor.New(cfg, repo, mc, notifier, loc)
	go func() {
		if err := mon.Run(ctx); err != nil && err != context.Canceled {
			log.Printf("[monitor] 退出: %v", err)
		}
	}()

	sched := scheduler.New(cfg, ag, repo, notifier, loc)
	if err := sched.Start(); err != nil {
		log.Fatalf("scheduler start: %v", err)
	}
	defer sched.Stop()

	router := session.New(repo, ag, mc, registry)

	if strings.EqualFold(cfg.WeChat.Mode, "clawbot") {
		apiSrv := api.NewServer(api.Config{
			Listen:   cfg.WeChat.ClawBot.Listen,
			APIToken: cfg.WeChat.ClawBot.APIToken,
		}, router)
		go func() {
			if err := apiSrv.ListenAndServe(ctx); err != nil && err != context.Canceled {
				log.Printf("[clawbot] API 退出: %v", err)
			}
		}()
		log.Println("[clawbot] 请按 integrations/openclaw/README.md 配置 OpenClaw 微信插件并扫码绑定")
	}

	// 个人微信（openwechat）在独立 goroutine 中运行。
	if strings.EqualFold(cfg.WeChat.Mode, "personal") {
		go func() {
			personalCfg := wechat.PersonalConfig{
				HotLoginFile:  cfg.WeChat.Personal.HotLoginFile,
				ListenGroups:  cfg.WeChat.Personal.ListenGroups,
				ListenFriends: cfg.WeChat.Personal.ListenFriends,
				NotifyGroups:  cfg.WeChat.Notify.Groups,
				NotifyUsers:   cfg.WeChat.Notify.Users,
			}
			personal := wechat.NewPersonal(personalCfg, router.Handle)
			if err := personal.Start(personalCfg); err != nil {
				log.Printf("[wechat] 启动失败: %v", err)
			}
		}()
	}

	if notifier != nil {
		_ = notifier.Send(ctx, notify.KindInfo, "Stock Agent 已启动",
			fmt.Sprintf("模式=%s, 时区=%s, 数据源=%s", cfg.WeChat.Mode, loc.String(), mc.Name()))
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	log.Println("Stock Agent 已启动，按 Ctrl+C 退出")
	<-sigCh
	log.Println("收到退出信号，正在停止…")
	cancel()
	time.Sleep(500 * time.Millisecond)
}

func runOnce(ctx context.Context, ag *agent.Agent, codes, scene string) {
	codes = strings.TrimSpace(codes)
	if codes == "" {
		log.Fatal("once 模式必须提供 -codes")
	}
	list := []string{}
	for _, c := range strings.Split(codes, ",") {
		c = strings.TrimSpace(c)
		if c != "" {
			list = append(list, c)
		}
	}
	out, err := ag.Analyze(ctx, list, scene)
	if err != nil {
		log.Fatalf("analyze: %v", err)
	}
	fmt.Println(out)
}

func buildNotifier(cfg *config.Config, _ *repository.Repository, _ *agent.Agent,
	_ market.Client, _ *skill.Registry) notify.Notifier {
	notifiers := []notify.Notifier{}
	switch strings.ToLower(cfg.WeChat.Mode) {
	case "work_webhook", "clawbot":
		if cfg.WeChat.WebhookURL != "" {
			notifiers = append(notifiers, wechat.NewWorkWebhook(cfg.WeChat.WebhookURL))
		}
	case "personal":
		// personal 的 notifier 在 main 中按需启动；此处不重复构造。
	}
	if len(notifiers) == 0 {
		return notify.Noop{}
	}
	return notify.Multi{Notifiers: notifiers}
}
