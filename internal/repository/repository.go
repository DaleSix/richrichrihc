// Package repository 封装数据库读写操作，对上层屏蔽 GORM 细节。
package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/richrichrihc/stock-agent/internal/model"
)

// ErrNotFound 表示资源不存在。
var ErrNotFound = errors.New("resource not found")

// Repository 聚合所有领域数据访问方法。
type Repository struct {
	db *gorm.DB
}

// New 构造 Repository 实例。
func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// DB 暴露底层 *gorm.DB（仅用于事务等高级场景）。
func (r *Repository) DB() *gorm.DB { return r.db }

// --- Stock ---

// UpsertStock 添加或更新一只跟踪股票。
func (r *Repository) UpsertStock(ctx context.Context, s *model.Stock) error {
	s.Code = strings.ToLower(strings.TrimSpace(s.Code))
	var existing model.Stock
	err := r.db.WithContext(ctx).Where("code = ?", s.Code).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.WithContext(ctx).Create(s).Error
	}
	if err != nil {
		return err
	}
	s.ID = existing.ID
	return r.db.WithContext(ctx).Model(&existing).Updates(map[string]any{
		"name":     s.Name,
		"symbol":   s.Symbol,
		"market":   s.Market,
		"industry": s.Industry,
		"tags":     s.Tags,
		"notes":    s.Notes,
		"watching": s.Watching,
	}).Error
}

// ListStocks 返回当前跟踪的全部股票（按 code 排序）。
func (r *Repository) ListStocks(ctx context.Context, onlyWatching bool) ([]model.Stock, error) {
	var rows []model.Stock
	q := r.db.WithContext(ctx).Order("code asc")
	if onlyWatching {
		q = q.Where("watching = ?", true)
	}
	return rows, q.Find(&rows).Error
}

// GetStockByCode 根据 code 查询。
func (r *Repository) GetStockByCode(ctx context.Context, code string) (*model.Stock, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	var s model.Stock
	if err := r.db.WithContext(ctx).Where("code = ?", code).First(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &s, nil
}

// SetWatching 切换关注状态。
func (r *Repository) SetWatching(ctx context.Context, code string, watching bool) error {
	code = strings.ToLower(strings.TrimSpace(code))
	res := r.db.WithContext(ctx).Model(&model.Stock{}).Where("code = ?", code).Update("watching", watching)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// RemoveStock 软删除股票。
func (r *Repository) RemoveStock(ctx context.Context, code string) error {
	code = strings.ToLower(strings.TrimSpace(code))
	res := r.db.WithContext(ctx).Where("code = ?", code).Delete(&model.Stock{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Quote ---

// SaveQuote 落库一条行情快照。
func (r *Repository) SaveQuote(ctx context.Context, q *model.Quote) error {
	if q.Capturedat.IsZero() {
		q.Capturedat = time.Now()
	}
	return r.db.WithContext(ctx).Create(q).Error
}

// LatestQuote 返回某只股票最近一条行情。
func (r *Repository) LatestQuote(ctx context.Context, code string) (*model.Quote, error) {
	var q model.Quote
	err := r.db.WithContext(ctx).Where("stock_code = ?", strings.ToLower(code)).
		Order("captured_at desc").First(&q).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	return &q, err
}

// --- KLine ---

// UpsertKLine 写入或更新一条日 K 数据。
func (r *Repository) UpsertKLine(ctx context.Context, k *model.KLine) error {
	var existing model.KLine
	err := r.db.WithContext(ctx).
		Where("stock_code = ? AND trade_date = ?", k.StockCode, k.TradeDate).
		First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return r.db.WithContext(ctx).Create(k).Error
	}
	if err != nil {
		return err
	}
	k.ID = existing.ID
	return r.db.WithContext(ctx).Model(&existing).Updates(k).Error
}

// RecentKLines 获取最近 N 条日 K（按日期升序）。
func (r *Repository) RecentKLines(ctx context.Context, code string, n int) ([]model.KLine, error) {
	var rows []model.KLine
	err := r.db.WithContext(ctx).Where("stock_code = ?", strings.ToLower(code)).
		Order("trade_date desc").Limit(n).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows, nil
}

// --- Analysis ---

// CreateAnalysis 保存一次分析结果。
func (r *Repository) CreateAnalysis(ctx context.Context, a *model.AnalysisRecord) error {
	return r.db.WithContext(ctx).Create(a).Error
}

// CreateSkillResult 保存子技能输出。
func (r *Repository) CreateSkillResult(ctx context.Context, s *model.SkillResult) error {
	return r.db.WithContext(ctx).Create(s).Error
}

// RecentAnalyses 查询某只股票最近 N 条分析记录。
func (r *Repository) RecentAnalyses(ctx context.Context, code string, n int) ([]model.AnalysisRecord, error) {
	var rows []model.AnalysisRecord
	err := r.db.WithContext(ctx).Where("stock_code = ?", strings.ToLower(code)).
		Order("created_at desc").Limit(n).Find(&rows).Error
	return rows, err
}

// --- Position ---

// CreatePosition 建仓。
func (r *Repository) CreatePosition(ctx context.Context, p *model.Position) error {
	p.StockCode = strings.ToLower(p.StockCode)
	if p.Status == "" {
		p.Status = "open"
	}
	if p.OpenedAt.IsZero() {
		p.OpenedAt = time.Now()
	}
	if p.PeakPrice == 0 {
		p.PeakPrice = p.AvgCost
	}
	return r.db.WithContext(ctx).Create(p).Error
}

// ListOpenPositions 获取全部未平仓的持仓。
func (r *Repository) ListOpenPositions(ctx context.Context) ([]model.Position, error) {
	var rows []model.Position
	return rows, r.db.WithContext(ctx).Where("status = ?", "open").Find(&rows).Error
}

// UpdatePeakPrice 更新持仓最高价用于追踪止损。
func (r *Repository) UpdatePeakPrice(ctx context.Context, id uint, peak float64) error {
	return r.db.WithContext(ctx).Model(&model.Position{}).Where("id = ?", id).
		Update("peak_price", peak).Error
}

// ClosePosition 平仓。
func (r *Repository) ClosePosition(ctx context.Context, id uint) error {
	now := time.Now()
	return r.db.WithContext(ctx).Model(&model.Position{}).Where("id = ?", id).
		Updates(map[string]any{"status": "closed", "closed_at": &now}).Error
}

// --- Trade Signal ---

// CreateSignal 保存一条交易信号。
func (r *Repository) CreateSignal(ctx context.Context, s *model.TradeSignal) error {
	s.StockCode = strings.ToLower(s.StockCode)
	return r.db.WithContext(ctx).Create(s).Error
}

// MarkSignalNotified 标记信号已推送。
func (r *Repository) MarkSignalNotified(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Model(&model.TradeSignal{}).Where("id = ?", id).
		Update("notified", true).Error
}

// HasRecentSignal 判断短时间内是否已经发过相同类型信号，避免轰炸。
func (r *Repository) HasRecentSignal(ctx context.Context, code, typ string, within time.Duration) (bool, error) {
	var c int64
	err := r.db.WithContext(ctx).Model(&model.TradeSignal{}).
		Where("stock_code = ? AND type = ? AND created_at > ?",
			strings.ToLower(code), typ, time.Now().Add(-within)).
		Count(&c).Error
	return c > 0, err
}
