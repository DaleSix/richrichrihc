package skill

import (
	"context"
	"fmt"
	"math"
)

// RiskSkill 评估近 N 日波动率、回撤等风险指标。
type RiskSkill struct{}

func NewRiskSkill() *RiskSkill { return &RiskSkill{} }

func (s *RiskSkill) Name() string { return "risk" }
func (s *RiskSkill) Description() string {
	return "风险评估：基于近期波动率、最大回撤、连续阴线等判断潜在风险。"
}

func (s *RiskSkill) Run(ctx context.Context, in *Input) (*Output, error) {
	if len(in.KLines) < 20 {
		return &Output{Skill: s.Name(), Verdict: VerdictNeutral, Summary: "K 线样本不足，风险评估跳过。"}, nil
	}

	closes := make([]float64, 0, len(in.KLines))
	for _, k := range in.KLines {
		closes = append(closes, k.Close)
	}
	rets := make([]float64, 0, len(closes)-1)
	for i := 1; i < len(closes); i++ {
		if closes[i-1] == 0 {
			continue
		}
		rets = append(rets, (closes[i]-closes[i-1])/closes[i-1])
	}

	// 20 日年化波动率（粗略）。
	n := 20
	if len(rets) < n {
		n = len(rets)
	}
	tail := rets[len(rets)-n:]
	mean := 0.0
	for _, v := range tail {
		mean += v
	}
	mean /= float64(n)
	variance := 0.0
	for _, v := range tail {
		d := v - mean
		variance += d * d
	}
	variance /= float64(n)
	std := math.Sqrt(variance)
	annualVol := std * math.Sqrt(252) * 100

	// 近 60 日最大回撤。
	mddLen := 60
	if len(closes) < mddLen {
		mddLen = len(closes)
	}
	tailClose := closes[len(closes)-mddLen:]
	peak := tailClose[0]
	maxDD := 0.0
	for _, c := range tailClose {
		if c > peak {
			peak = c
		}
		if peak > 0 {
			dd := (c - peak) / peak
			if dd < maxDD {
				maxDD = dd
			}
		}
	}

	// 连续阴线统计。
	consecRed := 0
	for i := len(in.KLines) - 1; i >= 0; i-- {
		k := in.KLines[i]
		if k.Close < k.Open {
			consecRed++
		} else {
			break
		}
	}

	score := 0.0
	reasons := []string{}
	switch {
	case annualVol >= 80:
		score -= 25
		reasons = append(reasons, fmt.Sprintf("年化波动率 %.1f%%，风险偏高", annualVol))
	case annualVol >= 50:
		score -= 12
		reasons = append(reasons, fmt.Sprintf("年化波动率 %.1f%%", annualVol))
	case annualVol < 25:
		score += 8
		reasons = append(reasons, fmt.Sprintf("波动率较低 %.1f%%，走势平稳", annualVol))
	}

	if maxDD <= -0.3 {
		score -= 25
		reasons = append(reasons, fmt.Sprintf("近 60 日最大回撤 %.1f%%", maxDD*100))
	} else if maxDD <= -0.15 {
		score -= 10
	}

	if consecRed >= 3 {
		score -= 10
		reasons = append(reasons, fmt.Sprintf("连续 %d 根阴线", consecRed))
	}

	score = clamp(score, -100, 100)
	verdict := scoreToVerdict(score)
	summary := fmt.Sprintf("风险评分 %.1f → %s。要点：%s。",
		score, verdict, joinReasons(reasons))

	return &Output{
		Skill:   s.Name(),
		Score:   score,
		Verdict: verdict,
		Summary: summary,
		Data: map[string]any{
			"annual_volatility_pct": annualVol,
			"max_drawdown_60d":      maxDD,
			"consecutive_red":       consecRed,
			"reasons":               reasons,
		},
	}, nil
}
