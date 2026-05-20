// Package market 封装 A 股行情数据采集能力，对上层屏蔽数据源差异。
package market

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/richrichrihc/stock-agent/internal/model"
)

// Quote 是市场实时行情快照（与 model.Quote 字段语义一致，但用于跨层传输）。
type Quote struct {
	Code         string
	Symbol       string
	Name         string
	Market       model.Market
	Price        float64
	Open         float64
	PrevClose    float64
	High         float64
	Low          float64
	Volume       int64
	Turnover     float64
	ChangePct    float64
	TurnoverRate float64
	PE           float64
	PB           float64
	MarketCap    float64
	BidAsk       string
	CapturedAt   time.Time
}

// KLine 表示日 K 数据。
type KLine struct {
	Date      string // yyyy-mm-dd
	Open      float64
	High      float64
	Low       float64
	Close     float64
	Volume    int64
	Turnover  float64
	ChangePct float64
}

// Client 是统一的行情数据访问接口。
type Client interface {
	// Quote 获取一只股票的实时行情。
	Quote(ctx context.Context, code string) (*Quote, error)
	// BatchQuote 批量获取行情，调用方传入形如 sh600519 的代码列表。
	BatchQuote(ctx context.Context, codes []string) (map[string]*Quote, error)
	// DailyKLines 获取最近 N 个交易日的日 K。
	DailyKLines(ctx context.Context, code string, n int) ([]KLine, error)
	// Name 返回数据源名称。
	Name() string
}

// NormalizeCode 将多种代码形式（600519 / SH600519 / sh.600519 / 600519.SH）
// 归一化成内部统一的 "sh600519" / "sz000001" 形式。
func NormalizeCode(input string) (code, symbol string, mkt model.Market, err error) {
	s := strings.ToLower(strings.TrimSpace(input))
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return "", "", "", errors.New("empty code")
	}

	switch {
	case strings.HasPrefix(s, "sh"):
		symbol = strings.TrimPrefix(s, "sh")
		mkt = model.MarketSH
	case strings.HasPrefix(s, "sz"):
		symbol = strings.TrimPrefix(s, "sz")
		mkt = model.MarketSZ
	case strings.HasPrefix(s, "bj"):
		symbol = strings.TrimPrefix(s, "bj")
		mkt = model.MarketBJ
	case strings.HasSuffix(s, "sh"):
		symbol = strings.TrimSuffix(s, "sh")
		mkt = model.MarketSH
	case strings.HasSuffix(s, "sz"):
		symbol = strings.TrimSuffix(s, "sz")
		mkt = model.MarketSZ
	case strings.HasSuffix(s, "bj"):
		symbol = strings.TrimSuffix(s, "bj")
		mkt = model.MarketBJ
	default:
		symbol = s
		mkt = inferMarketBySymbol(symbol)
	}

	if len(symbol) != 6 {
		return "", "", "", fmt.Errorf("invalid stock symbol: %s", input)
	}
	for _, r := range symbol {
		if r < '0' || r > '9' {
			return "", "", "", fmt.Errorf("invalid stock symbol: %s", input)
		}
	}
	code = string(strings.ToLower(string(mkt))) + symbol
	return code, symbol, mkt, nil
}

// inferMarketBySymbol 基于股票代码首位推断市场。
func inferMarketBySymbol(symbol string) model.Market {
	if len(symbol) == 0 {
		return model.MarketSH
	}
	switch symbol[0] {
	case '6', '9': // 6xx 主板 / 9xx B 股
		return model.MarketSH
	case '0', '2', '3': // 000/002/300/200 等
		return model.MarketSZ
	case '4', '8': // 4/8 北交所
		return model.MarketBJ
	case '5': // 5xx 沪市基金/ETF
		return model.MarketSH
	default:
		return model.MarketSH
	}
}

// IsTradingTime 判断当前是否处于 A 股交易时段（9:30-11:30, 13:00-15:00，工作日）。
// loc 通常应为 Asia/Shanghai。
func IsTradingTime(t time.Time, loc *time.Location) bool {
	if loc == nil {
		loc = time.Local
	}
	t = t.In(loc)
	switch t.Weekday() {
	case time.Saturday, time.Sunday:
		return false
	}
	hm := t.Hour()*100 + t.Minute()
	return (hm >= 930 && hm <= 1130) || (hm >= 1300 && hm <= 1500)
}
