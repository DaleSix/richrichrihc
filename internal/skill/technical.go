package skill

import (
	"context"
	"fmt"
	"math"

	"github.com/richrichrihc/stock-agent/internal/indicators"
)

// TechnicalSkill 综合 MA / MACD / RSI / KDJ / 布林带 做出技术面打分。
type TechnicalSkill struct{}

func NewTechnicalSkill() *TechnicalSkill { return &TechnicalSkill{} }

func (s *TechnicalSkill) Name() string { return "technical" }
func (s *TechnicalSkill) Description() string {
	return "技术面分析：综合 MA5/10/20/60、MACD、RSI、KDJ、BOLL，给出多空打分与关键位。"
}

func (s *TechnicalSkill) Run(ctx context.Context, in *Input) (*Output, error) {
	if len(in.KLines) < 30 {
		return &Output{
			Skill:   s.Name(),
			Verdict: VerdictNeutral,
			Score:   0,
			Summary: "K 线样本不足 30 个交易日，技术面分析跳过。",
		}, nil
	}
	highs := make([]float64, len(in.KLines))
	lows := make([]float64, len(in.KLines))
	closes := make([]float64, len(in.KLines))
	for i, k := range in.KLines {
		highs[i] = k.High
		lows[i] = k.Low
		closes[i] = k.Close
	}

	ma5 := indicators.SMA(closes, 5)
	ma10 := indicators.SMA(closes, 10)
	ma20 := indicators.SMA(closes, 20)
	ma60 := indicators.SMA(closes, 60)
	dif, dea, hist := indicators.MACD(closes, 12, 26, 9)
	rsi := indicators.RSI(closes, 14)
	k, d, j := indicators.KDJ(highs, lows, closes, 9, 3, 3)
	bbU, bbM, bbL := indicators.BollingerBands(closes, 20, 2)

	last := closes[len(closes)-1]
	score := 0.0
	reasons := []string{}

	if indicators.Last(ma5) > indicators.Last(ma10) && indicators.Last(ma10) > indicators.Last(ma20) {
		score += 25
		reasons = append(reasons, "短中期均线多头排列(MA5>MA10>MA20)")
	} else if indicators.Last(ma5) < indicators.Last(ma10) && indicators.Last(ma10) < indicators.Last(ma20) {
		score -= 25
		reasons = append(reasons, "均线空头排列(MA5<MA10<MA20)")
	}
	if last > indicators.Last(ma60) {
		score += 10
		reasons = append(reasons, "价格在 MA60 上方，趋势偏多")
	} else if indicators.Last(ma60) > 0 {
		score -= 10
		reasons = append(reasons, "价格跌破 MA60，中期趋势偏空")
	}

	lastDif, lastDea, lastHist := indicators.Last(dif), indicators.Last(dea), indicators.Last(hist)
	prevHist := 0.0
	if len(hist) >= 2 {
		prevHist = hist[len(hist)-2]
	}
	if lastDif > lastDea && lastHist > 0 {
		score += 15
		reasons = append(reasons, fmt.Sprintf("MACD 金叉/红柱(DIF=%.3f, DEA=%.3f)", lastDif, lastDea))
	}
	if lastDif < lastDea && lastHist < 0 {
		score -= 15
		reasons = append(reasons, fmt.Sprintf("MACD 死叉/绿柱(DIF=%.3f, DEA=%.3f)", lastDif, lastDea))
	}
	if math.Abs(lastHist) > math.Abs(prevHist) && lastHist > 0 {
		score += 5
		reasons = append(reasons, "MACD 红柱放大，动能增强")
	}

	lastRSI := indicators.Last(rsi)
	switch {
	case lastRSI >= 80:
		score -= 15
		reasons = append(reasons, fmt.Sprintf("RSI=%.1f 进入超买区，警惕回落", lastRSI))
	case lastRSI >= 60:
		score += 8
		reasons = append(reasons, fmt.Sprintf("RSI=%.1f 偏强势", lastRSI))
	case lastRSI <= 20:
		score += 12
		reasons = append(reasons, fmt.Sprintf("RSI=%.1f 严重超卖，可能反弹", lastRSI))
	case lastRSI <= 35:
		score -= 5
		reasons = append(reasons, fmt.Sprintf("RSI=%.1f 偏弱", lastRSI))
	}

	lastK, lastD, lastJ := indicators.Last(k), indicators.Last(d), indicators.Last(j)
	if lastK > lastD && lastJ > 50 {
		score += 8
		reasons = append(reasons, fmt.Sprintf("KDJ 多头(K=%.1f, D=%.1f, J=%.1f)", lastK, lastD, lastJ))
	} else if lastK < lastD && lastJ < 50 {
		score -= 8
		reasons = append(reasons, fmt.Sprintf("KDJ 空头(K=%.1f, D=%.1f, J=%.1f)", lastK, lastD, lastJ))
	}

	lastU, lastM, lastL := indicators.Last(bbU), indicators.Last(bbM), indicators.Last(bbL)
	if lastU > 0 && lastL > 0 {
		switch {
		case last >= lastU:
			score -= 5
			reasons = append(reasons, "价格触及布林上轨，短期超买")
		case last <= lastL:
			score += 5
			reasons = append(reasons, "价格触及布林下轨，短期超卖")
		}
	}

	score = clamp(score, -100, 100)
	verdict := scoreToVerdict(score)

	summary := fmt.Sprintf("技术评分 %.1f → %s。要点：%s。关键位：MA20=%.2f, MA60=%.2f, BBMid=%.2f。",
		score, verdict, joinReasons(reasons), indicators.Last(ma20), indicators.Last(ma60), lastM)

	return &Output{
		Skill:   s.Name(),
		Score:   score,
		Verdict: verdict,
		Summary: summary,
		Data: map[string]any{
			"close":     last,
			"ma5":       indicators.Last(ma5),
			"ma10":      indicators.Last(ma10),
			"ma20":      indicators.Last(ma20),
			"ma60":      indicators.Last(ma60),
			"macd_dif":  lastDif,
			"macd_dea":  lastDea,
			"macd_hist": lastHist,
			"rsi14":     lastRSI,
			"kdj_k":     lastK,
			"kdj_d":     lastD,
			"kdj_j":     lastJ,
			"boll_up":   lastU,
			"boll_mid":  lastM,
			"boll_low":  lastL,
			"reasons":   reasons,
		},
	}, nil
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func scoreToVerdict(s float64) Verdict {
	switch {
	case s >= 60:
		return VerdictStrongBuy
	case s >= 20:
		return VerdictBuy
	case s <= -60:
		return VerdictStrongSell
	case s <= -20:
		return VerdictSell
	default:
		return VerdictHold
	}
}

func joinReasons(rs []string) string {
	out := ""
	for i, r := range rs {
		if i > 0 {
			out += "；"
		}
		out += r
	}
	if out == "" {
		out = "无明显信号"
	}
	return out
}
