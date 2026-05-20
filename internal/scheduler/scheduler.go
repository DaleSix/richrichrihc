// Package scheduler 提供基于 robfig/cron 的定时任务调度，
// 覆盖盘前分析、开盘判定、午盘小结、收盘复盘、每日总结等场景。
package scheduler

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/richrichrihc/stock-agent/internal/agent"
	"github.com/richrichrihc/stock-agent/internal/config"
	"github.com/richrichrihc/stock-agent/internal/notify"
	"github.com/richrichrihc/stock-agent/internal/repository"
)

// Scheduler 是封装好的定时任务管理器。
type Scheduler struct {
	cfg      *config.Config
	cron     *cron.Cron
	agent    *agent.Agent
	repo     *repository.Repository
	notifier notify.Notifier
}

// New 创建一个 Scheduler。
func New(cfg *config.Config, ag *agent.Agent, repo *repository.Repository, n notify.Notifier, loc *time.Location) *Scheduler {
	if loc == nil {
		loc = time.Local
	}
	c := cron.New(cron.WithSeconds(), cron.WithLocation(loc))
	return &Scheduler{cfg: cfg, cron: c, agent: ag, repo: repo, notifier: n}
}

// Start 注册所有计划任务并启动调度。
func (s *Scheduler) Start() error {
	specs := map[string]struct {
		spec string
		scene string
		title string
	}{
		"pre_open":      {s.cfg.Schedule.PreOpenAnalyze, "pre_open", "盘前分析"},
		"open":          {s.cfg.Schedule.OpenCheck, "open", "开盘判定"},
		"midday":        {s.cfg.Schedule.MiddayReview, "midday", "午盘小结"},
		"close":         {s.cfg.Schedule.CloseReview, "close", "收盘复盘"},
		"daily_summary": {s.cfg.Schedule.DailySummary, "daily", "每日总结"},
	}
	for name, item := range specs {
		if strings.TrimSpace(item.spec) == "" {
			continue
		}
		entry := item
		_, err := s.cron.AddFunc(entry.spec, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			if err := s.runScene(ctx, entry.scene, entry.title); err != nil {
				log.Printf("[scheduler] %s 任务执行失败: %v", entry.scene, err)
			}
		})
		if err != nil {
			return fmt.Errorf("add cron %s: %w", name, err)
		}
		log.Printf("[scheduler] 注册任务 %s -> %s", name, entry.spec)
	}
	s.cron.Start()
	return nil
}

// Stop 停止调度。
func (s *Scheduler) Stop() {
	if s.cron != nil {
		s.cron.Stop()
	}
}

func (s *Scheduler) runScene(ctx context.Context, scene, title string) error {
	stocks, err := s.repo.ListStocks(ctx, true)
	if err != nil {
		return err
	}
	if len(stocks) == 0 {
		log.Printf("[scheduler] 暂无关注股票，跳过 %s", scene)
		return nil
	}
	codes := make([]string, 0, len(stocks))
	for _, st := range stocks {
		codes = append(codes, st.Code)
	}
	log.Printf("[scheduler] 开始执行 %s, 股票数 %d", scene, len(codes))
	out, err := s.agent.Analyze(ctx, codes, scene)
	if err != nil {
		return err
	}
	if s.notifier != nil {
		_ = s.notifier.Send(ctx, notify.KindAnalysis, title, out)
	}
	return nil
}
