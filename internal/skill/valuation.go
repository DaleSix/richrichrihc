package skill

import (
	"context"
	"fmt"
)

// ValuationSkill 基于实时行情中的 PE/PB/总市值，给出粗略的估值评分。
//
// 该实现作为示例，鼓励用户在生产中接入更专业的财务数据源
// （如交易所披露、Wind/同花顺 API 等），并保持本 Skill 接口一致。
type ValuationSkill struct{}

func NewValuationSkill() *ValuationSkill { return &ValuationSkill{} }

func (s *ValuationSkill) Name() string { return "valuation" }
func (s *ValuationSkill) Description() string {
	return "估值评估：基于 PE/PB 等基本面指标判断股价的相对估值高低。"
}

func (s *ValuationSkill) Run(ctx context.Context, in *Input) (*Output, error) {
	if in.Quote == nil {
		return &Output{Skill: s.Name(), Verdict: VerdictNeutral, Summary: "缺少实时行情，估值跳过。"}, nil
	}
	pe := in.Quote.PE
	pb := in.Quote.PB
	mc := in.Quote.MarketCap

	score := 0.0
	reasons := []string{}
	switch {
	case pe > 0 && pe < 15:
		score += 25
		reasons = append(reasons, fmt.Sprintf("PE=%.2f 低估区", pe))
	case pe > 0 && pe < 25:
		score += 10
		reasons = append(reasons, fmt.Sprintf("PE=%.2f 合理偏低", pe))
	case pe > 50:
		score -= 25
		reasons = append(reasons, fmt.Sprintf("PE=%.2f 估值过高", pe))
	case pe > 35:
		score -= 10
		reasons = append(reasons, fmt.Sprintf("PE=%.2f 估值偏高", pe))
	case pe < 0:
		score -= 15
		reasons = append(reasons, "PE 为负，公司处于亏损或一次性损益")
	}

	switch {
	case pb > 0 && pb < 1:
		score += 15
		reasons = append(reasons, fmt.Sprintf("PB=%.2f 跌破净资产", pb))
	case pb > 0 && pb < 2:
		score += 5
		reasons = append(reasons, fmt.Sprintf("PB=%.2f 估值健康", pb))
	case pb > 6:
		score -= 15
		reasons = append(reasons, fmt.Sprintf("PB=%.2f 远高于行业均值", pb))
	}

	if mc > 0 {
		switch {
		case mc < 50:
			reasons = append(reasons, fmt.Sprintf("总市值 %.1f 亿(小盘股)，波动较大", mc))
		case mc > 5000:
			reasons = append(reasons, fmt.Sprintf("总市值 %.1f 亿(超大盘)，弹性偏弱", mc))
		}
	}

	score = clamp(score, -100, 100)
	verdict := scoreToVerdict(score)
	summary := fmt.Sprintf("估值评分 %.1f → %s。要点：%s。",
		score, verdict, joinReasons(reasons))
	return &Output{
		Skill:   s.Name(),
		Score:   score,
		Verdict: verdict,
		Summary: summary,
		Data: map[string]any{
			"pe":         pe,
			"pb":         pb,
			"market_cap": mc,
			"reasons":    reasons,
		},
	}, nil
}
