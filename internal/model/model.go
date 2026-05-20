// Package model 定义业务领域模型与数据库 ORM 模型。
package model

import (
	"time"

	"gorm.io/gorm"
)

// Market 表示证券所在市场。
type Market string

const (
	MarketSH Market = "SH" // 上交所
	MarketSZ Market = "SZ" // 深交所
	MarketBJ Market = "BJ" // 北交所
)

// Stock 表示被纳入跟踪的一只 A 股股票。
type Stock struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Code      string         `gorm:"uniqueIndex;size:16;not null" json:"code"` // 形如 sh600519
	Symbol    string         `gorm:"size:16;not null" json:"symbol"`            // 形如 600519
	Market    Market         `gorm:"size:4;not null" json:"market"`
	Name      string         `gorm:"size:64" json:"name"`
	Industry  string         `gorm:"size:64" json:"industry,omitempty"`
	Tags      string         `gorm:"size:256" json:"tags,omitempty"` // 逗号分隔
	Notes     string         `gorm:"type:text" json:"notes,omitempty"`
	Watching  bool           `gorm:"default:true" json:"watching"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// Position 表示一笔持仓（含成本与风控参数）。
type Position struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	StockID       uint      `gorm:"index;not null" json:"stock_id"`
	StockCode     string    `gorm:"index;size:16;not null" json:"stock_code"`
	Quantity      int64     `json:"quantity"`
	AvgCost       float64   `json:"avg_cost"`
	StopLossPct   float64   `json:"stop_loss_pct"`
	TakeProfitPct float64   `json:"take_profit_pct"`
	TrailingStop  float64   `json:"trailing_stop_pct"`
	PeakPrice     float64   `json:"peak_price"` // 持仓期间最高价，用于追踪止损
	Status        string    `gorm:"size:16;default:open" json:"status"` // open / closed
	OpenedAt      time.Time `json:"opened_at"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Quote 表示某一时刻的行情快照（实时盯盘抓取的数据）。
type Quote struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	StockCode  string    `gorm:"index;size:16;not null" json:"stock_code"`
	Name       string    `gorm:"size:64" json:"name"`
	Price      float64   `json:"price"`
	Open       float64   `json:"open"`
	PrevClose  float64   `json:"prev_close"`
	High       float64   `json:"high"`
	Low        float64   `json:"low"`
	Volume     int64     `json:"volume"`     // 手
	Turnover   float64   `json:"turnover"`   // 元
	ChangePct  float64   `json:"change_pct"` // 涨跌幅 %
	TurnoverRate float64 `json:"turnover_rate,omitempty"`
	PE         float64   `json:"pe,omitempty"`
	PB         float64   `json:"pb,omitempty"`
	MarketCap  float64   `json:"market_cap,omitempty"` // 总市值（亿元）
	BidAsk     string    `gorm:"type:text" json:"bid_ask,omitempty"`
	Capturedat time.Time `gorm:"index" json:"captured_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// KLine 表示日 K 线数据。
type KLine struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	StockCode string    `gorm:"index:idx_kline_code_date,unique;size:16;not null" json:"stock_code"`
	TradeDate string    `gorm:"index:idx_kline_code_date,unique;size:10;not null" json:"trade_date"` // yyyy-mm-dd
	Open      float64   `json:"open"`
	High      float64   `json:"high"`
	Low       float64   `json:"low"`
	Close     float64   `json:"close"`
	Volume    int64     `json:"volume"`
	Turnover  float64   `json:"turnover"`
	ChangePct float64   `json:"change_pct"`
	CreatedAt time.Time `json:"created_at"`
}

// AnalysisRecord 保存 Agent 对一只股票的一次完整分析输出。
type AnalysisRecord struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	StockCode   string    `gorm:"index;size:16;not null" json:"stock_code"`
	Scene       string    `gorm:"size:32;index" json:"scene"` // pre_open/open/midday/close/realtime/manual
	Score       float64   `json:"score"`                       // -100 ~ 100
	Action      string    `gorm:"size:16" json:"action"`       // buy/sell/hold/observe
	Confidence  float64   `json:"confidence"`                  // 0 ~ 1
	Summary     string    `gorm:"type:text" json:"summary"`
	Detail      string    `gorm:"type:text" json:"detail"`
	SkillsUsed  string    `gorm:"size:256" json:"skills_used"` // 逗号分隔
	GeneratedBy string    `gorm:"size:64" json:"generated_by"`
	CreatedAt   time.Time `gorm:"index" json:"created_at"`
}

// SkillResult 保存某个 Skill 在一次分析中的输出，便于回溯审计。
type SkillResult struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	AnalysisID uint      `gorm:"index" json:"analysis_id"`
	StockCode  string    `gorm:"index;size:16;not null" json:"stock_code"`
	Skill      string    `gorm:"size:64;index" json:"skill"`
	Score      float64   `json:"score"`
	Verdict    string    `gorm:"size:32" json:"verdict"`
	Data       string    `gorm:"type:text" json:"data"`
	CreatedAt  time.Time `json:"created_at"`
}

// TradeSignal 表示一次买入/卖出/止盈/止损信号。
type TradeSignal struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	StockCode  string    `gorm:"index;size:16;not null" json:"stock_code"`
	Type       string    `gorm:"size:16;index" json:"type"`   // buy/sell/take_profit/stop_loss/trailing_stop
	Price      float64   `json:"price"`
	Reason     string    `gorm:"type:text" json:"reason"`
	Triggered  bool      `gorm:"default:false" json:"triggered"`
	Notified   bool      `gorm:"default:false" json:"notified"`
	Source     string    `gorm:"size:32" json:"source"` // monitor/agent/manual
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
}

// AllModels 返回所有需要 AutoMigrate 的 ORM 模型。
func AllModels() []any {
	return []any{
		&Stock{},
		&Position{},
		&Quote{},
		&KLine{},
		&AnalysisRecord{},
		&SkillResult{},
		&TradeSignal{},
	}
}
