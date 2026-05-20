package skill

import (
	"context"
	"fmt"
)

// MomentumSkill 基于近期成交量与换手率，判断资金活跃度与短期动量。
type MomentumSkill struct{}

func NewMomentumSkill() *MomentumSkill { return &MomentumSkill{} }

func (s *MomentumSkill) Name() string { return "momentum" }
func (s *MomentumSkill) Description() string {
	return "动量与资金面：基于近 N 日成交量、换手率以及当日涨跌幅判断资金活跃度。"
}

func (s *MomentumSkill) Run(ctx context.Context, in *Input) (*Output, error) {
	if len(in.KLines) < 10 {
		return &Output{Skill: s.Name(), Verdict: VerdictNeutral, Summary: "K 线样本不足，动量分析跳过。"}, nil
	}
	last := in.KLines[len(in.KLines)-1]
	prev := in.KLines[len(in.KLines)-2]

	// 近 5/20 日均量。
	avgVol := func(n int) float64 {
		start := len(in.KLines) - n
		if start < 0 {
			start = 0
		}
		var sum int64
		for _, k := range in.KLines[start:] {
			sum += k.Volume
		}
		if len(in.KLines[start:]) == 0 {
			return 0
		}
		return float64(sum) / float64(len(in.KLines[start:]))
	}
	avg5 := avgVol(5)
	avg20 := avgVol(20)

	score := 0.0
	reasons := []string{}

	if avg20 > 0 {
		ratio := float64(last.Volume) / avg20
		switch {
		case ratio >= 2.5:
			score += 25
			reasons = append(reasons, fmt.Sprintf("放量 %.1f 倍于 20 日均量", ratio))
		case ratio >= 1.5:
			score += 12
			reasons = append(reasons, fmt.Sprintf("温和放量(%.1fx)", ratio))
		case ratio <= 0.5:
			score -= 10
			reasons = append(reasons, fmt.Sprintf("缩量(%.1fx)，缺乏资金参与", ratio))
		}
	}

	if avg5 > 0 && avg20 > 0 {
		if avg5 > avg20 {
			score += 5
			reasons = append(reasons, "近期均量上升，活跃度提升")
		} else {
			score -= 3
		}
	}

	dayChange := last.ChangePct
	if dayChange == 0 && prev.Close > 0 {
		dayChange = (last.Close - prev.Close) / prev.Close * 100
	}
	switch {
	case dayChange >= 5:
		score += 15
		reasons = append(reasons, fmt.Sprintf("当日大涨 %.2f%%", dayChange))
	case dayChange >= 2:
		score += 8
	case dayChange <= -5:
		score -= 15
		reasons = append(reasons, fmt.Sprintf("当日大跌 %.2f%%", dayChange))
	case dayChange <= -2:
		score -= 8
	}

	if in.Quote != nil {
		switch {
		case in.Quote.TurnoverRate >= 10:
			score += 8
			reasons = append(reasons, fmt.Sprintf("换手率 %.2f%%，资金高度活跃", in.Quote.TurnoverRate))
		case in.Quote.TurnoverRate >= 5:
			score += 4
		case in.Quote.TurnoverRate > 0 && in.Quote.TurnoverRate < 1:
			score -= 4
			reasons = append(reasons, fmt.Sprintf("换手率仅 %.2f%%，关注度低", in.Quote.TurnoverRate))
		}
	}

	score = clamp(score, -100, 100)
	verdict := scoreToVerdict(score)
	summary := fmt.Sprintf("动量评分 %.1f → %s。要点：%s。",
		score, verdict, joinReasons(reasons))

	return &Output{
		Skill:   s.Name(),
		Score:   score,
		Verdict: verdict,
		Summary: summary,
		Data: map[string]any{
			"avg_vol_5":     avg5,
			"avg_vol_20":    avg20,
			"day_change":    dayChange,
			"turnover_rate": ifNonNilTurnover(in),
			"reasons":       reasons,
		},
	}, nil
}

func ifNonNilTurnover(in *Input) float64 {
	if in.Quote == nil {
		return 0
	}
	return in.Quote.TurnoverRate
}
