// Package skill 定义可插拔的股票分析技能体系。
//
// 一个 Skill 接收上下文（行情、K 线、配置等），输出对单只股票的
// 一次结构化判断。多个 Skill 可以被 Agent 编排为完整分析。
package skill

import (
	"context"
	"sort"
	"sync"

	"github.com/richrichrihc/stock-agent/internal/market"
	"github.com/richrichrihc/stock-agent/internal/model"
)

// Verdict 是单个技能给出的方向性结论。
type Verdict string

const (
	VerdictStrongBuy  Verdict = "strong_buy"
	VerdictBuy        Verdict = "buy"
	VerdictHold       Verdict = "hold"
	VerdictSell       Verdict = "sell"
	VerdictStrongSell Verdict = "strong_sell"
	VerdictNeutral    Verdict = "neutral"
)

// Input 是 Skill 执行所需的全部上下文。
type Input struct {
	Stock  model.Stock
	Quote  *market.Quote
	KLines []market.KLine // 升序：旧 -> 新
	// 自定义参数，便于不同场景下调整 skill 行为。
	Params map[string]any
}

// Output 是 Skill 的标准化输出。
type Output struct {
	Skill   string  // 技能名称
	Score   float64 // -100 ~ 100，正向越大越看多
	Verdict Verdict // 方向性结论
	Summary string  // 给 LLM/用户阅读的中文要点
	// Data 是结构化数据，便于落库审计或被其他技能消费。
	Data map[string]any
}

// Skill 是所有股票分析技能必须实现的接口。
type Skill interface {
	// Name 唯一标识。
	Name() string
	// Description LLM 可读的能力描述（中文）。
	Description() string
	// Run 执行技能。
	Run(ctx context.Context, in *Input) (*Output, error)
}

// Registry 是线程安全的技能注册中心。
type Registry struct {
	mu     sync.RWMutex
	skills map[string]Skill
}

// NewRegistry 构造一个空的注册中心。
func NewRegistry() *Registry {
	return &Registry{skills: make(map[string]Skill)}
}

// Register 注册一个 Skill。重复名称会被覆盖（便于热替换）。
func (r *Registry) Register(s Skill) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.skills[s.Name()] = s
}

// Get 按名获取。
func (r *Registry) Get(name string) (Skill, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.skills[name]
	return s, ok
}

// List 返回所有已注册技能，按名字字典序。
func (r *Registry) List() []Skill {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Skill, 0, len(r.skills))
	for _, s := range r.skills {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}

// RunAll 串行执行全部技能，单个失败不影响其他。
func (r *Registry) RunAll(ctx context.Context, in *Input) []SkillRun {
	skills := r.List()
	results := make([]SkillRun, 0, len(skills))
	for _, s := range skills {
		run := SkillRun{Name: s.Name()}
		out, err := s.Run(ctx, in)
		if err != nil {
			run.Err = err
		} else {
			run.Output = out
		}
		results = append(results, run)
	}
	return results
}

// SkillRun 包含一次技能执行的输入与结果。
type SkillRun struct {
	Name   string
	Output *Output
	Err    error
}
