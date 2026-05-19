// Package monitor 提供实时盯盘能力：定时拉取行情、判断止盈/止损/追踪止损。
package monitor

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/richrichrihc/stock-agent/internal/config"
	"github.com/richrichrihc/stock-agent/internal/market"
	"github.com/richrichrihc/stock-agent/internal/model"
	"github.com/richrichrihc/stock-agent/internal/notify"
	"github.com/richrichrihc/stock-agent/internal/repository"
)

// Monitor 周期性扫描全部跟踪的股票及持仓，识别交易信号。
type Monitor struct {
	cfg      *config.Config
	repo     *repository.Repository
	market   market.Client
	notifier notify.Notifier
	loc      *time.Location

	mu      sync.Mutex
	running bool
}

// New 创建监控实例。
func New(cfg *config.Config, repo *repository.Repository, mc market.Client, n notify.Notifier, loc *time.Location) *Monitor {
	if loc == nil {
		loc = time.Local
	}
	return &Monitor{cfg: cfg, repo: repo, market: mc, notifier: n, loc: loc}
}

// Run 启动一个阻塞式循环，直到 ctx 取消。
func (m *Monitor) Run(ctx context.Context) error {
	interval := m.cfg.Market.RealtimeInterval()
	t := time.NewTicker(interval)
	defer t.Stop()
	log.Printf("[monitor] 启动实时盯盘，间隔 %s", interval)
	for {
		select {
		case <-ctx.Done():
			log.Println("[monitor] 停止")
			return ctx.Err()
		case <-t.C:
			if m.cfg.Market.TradingOnly && !market.IsTradingTime(time.Now(), m.loc) {
				continue
			}
			if err := m.Tick(ctx); err != nil {
				log.Printf("[monitor] tick 错误: %v", err)
			}
		}
	}
}

// Tick 执行一次盯盘扫描。
func (m *Monitor) Tick(ctx context.Context) error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	m.running = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
	}()

	stocks, err := m.repo.ListStocks(ctx, true)
	if err != nil {
		return err
	}
	if len(stocks) == 0 {
		return nil
	}

	codes := make([]string, 0, len(stocks))
	codeIndex := make(map[string]model.Stock, len(stocks))
	for _, s := range stocks {
		codes = append(codes, s.Code)
		codeIndex[s.Code] = s
	}
	quotes, err := m.market.BatchQuote(ctx, codes)
	if err != nil {
		return err
	}

	positions, err := m.repo.ListOpenPositions(ctx)
	if err != nil {
		return err
	}
	posByCode := make(map[string][]model.Position, len(positions))
	for _, p := range positions {
		posByCode[p.StockCode] = append(posByCode[p.StockCode], p)
	}

	for code, q := range quotes {
		_ = m.repo.SaveQuote(ctx, &model.Quote{
			StockCode: code, Name: q.Name, Price: q.Price, Open: q.Open,
			PrevClose: q.PrevClose, High: q.High, Low: q.Low, Volume: q.Volume,
			Turnover: q.Turnover, ChangePct: q.ChangePct, TurnoverRate: q.TurnoverRate,
			PE: q.PE, PB: q.PB, MarketCap: q.MarketCap, BidAsk: q.BidAsk,
			Capturedat: q.CapturedAt,
		})
		m.checkAbnormalMove(ctx, codeIndex[code], q)
		for _, p := range posByCode[code] {
			m.checkPositionRisk(ctx, p, q)
		}
	}
	return nil
}

// checkAbnormalMove 对未持仓股票，监控异常波动（暴涨/暴跌）。
func (m *Monitor) checkAbnormalMove(ctx context.Context, stock model.Stock, q *market.Quote) {
	if q == nil {
		return
	}
	threshold := 5.0
	if q.ChangePct >= threshold {
		m.emit(ctx, q.Code, "abnormal_up", q.Price,
			fmt.Sprintf("%s(%s) 异动上涨 %.2f%%，当前价 %.2f", stock.Name, q.Code, q.ChangePct, q.Price))
	}
	if q.ChangePct <= -threshold {
		m.emit(ctx, q.Code, "abnormal_down", q.Price,
			fmt.Sprintf("%s(%s) 异动下跌 %.2f%%，当前价 %.2f", stock.Name, q.Code, q.ChangePct, q.Price))
	}
}

// checkPositionRisk 对持仓做止盈/止损/追踪止损判断。
func (m *Monitor) checkPositionRisk(ctx context.Context, p model.Position, q *market.Quote) {
	if q == nil || q.Price <= 0 || p.AvgCost <= 0 {
		return
	}
	pnlPct := (q.Price - p.AvgCost) / p.AvgCost * 100

	stopLoss := p.StopLossPct
	if stopLoss == 0 {
		stopLoss = m.cfg.Risk.StopLossPct
	}
	takeProfit := p.TakeProfitPct
	if takeProfit == 0 {
		takeProfit = m.cfg.Risk.TakeProfitPct
	}
	trailing := p.TrailingStop
	if trailing == 0 {
		trailing = m.cfg.Risk.TrailingStopPct
	}

	if q.Price > p.PeakPrice {
		if err := m.repo.UpdatePeakPrice(ctx, p.ID, q.Price); err == nil {
			p.PeakPrice = q.Price
		}
	}

	switch {
	case pnlPct <= stopLoss:
		m.emit(ctx, p.StockCode, "stop_loss", q.Price,
			fmt.Sprintf("⚠️ 触发止损：%s 当前价 %.2f，浮亏 %.2f%%（成本 %.2f，止损线 %.2f%%）",
				p.StockCode, q.Price, pnlPct, p.AvgCost, stopLoss))
	case pnlPct >= takeProfit:
		m.emit(ctx, p.StockCode, "take_profit", q.Price,
			fmt.Sprintf("🎯 触发止盈：%s 当前价 %.2f，浮盈 %.2f%%（成本 %.2f，止盈线 %.2f%%）",
				p.StockCode, q.Price, pnlPct, p.AvgCost, takeProfit))
	default:
		if p.PeakPrice > 0 && trailing > 0 {
			drawdown := (q.Price - p.PeakPrice) / p.PeakPrice * 100
			if drawdown <= -trailing && pnlPct > 0 {
				m.emit(ctx, p.StockCode, "trailing_stop", q.Price,
					fmt.Sprintf("📉 追踪止损：%s 从高位 %.2f 回撤 %.2f%%（当前 %.2f，浮盈 %.2f%%）",
						p.StockCode, p.PeakPrice, drawdown, q.Price, pnlPct))
			}
		}
	}
}

// emit 落库交易信号并推送（带去重）。
func (m *Monitor) emit(ctx context.Context, code, kind string, price float64, msg string) {
	exists, _ := m.repo.HasRecentSignal(ctx, code, kind, 10*time.Minute)
	if exists {
		return
	}
	sig := &model.TradeSignal{
		StockCode: code, Type: kind, Price: price, Reason: msg,
		Source: "monitor", CreatedAt: time.Now(),
	}
	if err := m.repo.CreateSignal(ctx, sig); err != nil {
		log.Printf("[monitor] save signal err: %v", err)
		return
	}
	if m.notifier != nil {
		_ = m.notifier.Send(ctx, notify.KindSignal, "交易信号 "+kind, msg)
	}
	_ = m.repo.MarkSignalNotified(ctx, sig.ID)
}
