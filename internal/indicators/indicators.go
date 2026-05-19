// Package indicators 提供常用的 A 股技术指标计算函数。
//
// 所有函数仅依赖输入切片，不做并发或缓存，方便单元测试。
package indicators

import "math"

// SMA 简单移动平均。
func SMA(values []float64, period int) []float64 {
	out := make([]float64, len(values))
	if period <= 0 {
		return out
	}
	sum := 0.0
	for i, v := range values {
		sum += v
		if i >= period {
			sum -= values[i-period]
		}
		if i+1 >= period {
			out[i] = sum / float64(period)
		}
	}
	return out
}

// EMA 指数移动平均。
func EMA(values []float64, period int) []float64 {
	out := make([]float64, len(values))
	if period <= 0 || len(values) == 0 {
		return out
	}
	k := 2.0 / float64(period+1)
	out[0] = values[0]
	for i := 1; i < len(values); i++ {
		out[i] = values[i]*k + out[i-1]*(1-k)
	}
	return out
}

// MACD 返回 DIF、DEA、HIST（柱）。
func MACD(closes []float64, fast, slow, signal int) (dif, dea, hist []float64) {
	emaFast := EMA(closes, fast)
	emaSlow := EMA(closes, slow)
	dif = make([]float64, len(closes))
	for i := range closes {
		dif[i] = emaFast[i] - emaSlow[i]
	}
	dea = EMA(dif, signal)
	hist = make([]float64, len(closes))
	for i := range closes {
		hist[i] = 2 * (dif[i] - dea[i])
	}
	return
}

// RSI 计算 Wilder 平滑的 RSI。
func RSI(closes []float64, period int) []float64 {
	out := make([]float64, len(closes))
	if len(closes) < period+1 || period <= 0 {
		return out
	}
	var gainSum, lossSum float64
	for i := 1; i <= period; i++ {
		change := closes[i] - closes[i-1]
		if change >= 0 {
			gainSum += change
		} else {
			lossSum -= change
		}
	}
	avgGain := gainSum / float64(period)
	avgLoss := lossSum / float64(period)
	for i := period; i < len(closes); i++ {
		if i > period {
			change := closes[i] - closes[i-1]
			gain, loss := 0.0, 0.0
			if change >= 0 {
				gain = change
			} else {
				loss = -change
			}
			avgGain = (avgGain*float64(period-1) + gain) / float64(period)
			avgLoss = (avgLoss*float64(period-1) + loss) / float64(period)
		}
		if avgLoss == 0 {
			out[i] = 100
			continue
		}
		rs := avgGain / avgLoss
		out[i] = 100 - 100/(1+rs)
	}
	return out
}

// KDJ 计算经典 9/3/3 参数下的 K、D、J 序列。
func KDJ(highs, lows, closes []float64, n, m1, m2 int) (k, d, j []float64) {
	length := len(closes)
	k = make([]float64, length)
	d = make([]float64, length)
	j = make([]float64, length)
	if length == 0 {
		return
	}
	if n <= 0 {
		n = 9
	}
	if m1 <= 0 {
		m1 = 3
	}
	if m2 <= 0 {
		m2 = 3
	}
	k[0] = 50
	d[0] = 50
	for i := 0; i < length; i++ {
		start := i - n + 1
		if start < 0 {
			start = 0
		}
		hh := highs[start]
		ll := lows[start]
		for x := start + 1; x <= i; x++ {
			if highs[x] > hh {
				hh = highs[x]
			}
			if lows[x] < ll {
				ll = lows[x]
			}
		}
		var rsv float64
		if hh-ll == 0 {
			rsv = 50
		} else {
			rsv = (closes[i] - ll) / (hh - ll) * 100
		}
		if i == 0 {
			k[i] = (2.0/3.0)*50 + (1.0/3.0)*rsv
			d[i] = (2.0/3.0)*50 + (1.0/3.0)*k[i]
		} else {
			k[i] = (float64(m1-1)*k[i-1] + rsv) / float64(m1)
			d[i] = (float64(m2-1)*d[i-1] + k[i]) / float64(m2)
		}
		j[i] = 3*k[i] - 2*d[i]
	}
	return
}

// BollingerBands 返回上中下三轨。
func BollingerBands(closes []float64, period int, k float64) (upper, mid, lower []float64) {
	mid = SMA(closes, period)
	upper = make([]float64, len(closes))
	lower = make([]float64, len(closes))
	if period <= 0 {
		return
	}
	for i := range closes {
		if i+1 < period {
			continue
		}
		mean := mid[i]
		var sumSq float64
		for j := i - period + 1; j <= i; j++ {
			d := closes[j] - mean
			sumSq += d * d
		}
		std := math.Sqrt(sumSq / float64(period))
		upper[i] = mean + k*std
		lower[i] = mean - k*std
	}
	return
}

// Last 取序列尾部值，长度不足返回 0。
func Last(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	return v[len(v)-1]
}

// LastN 取尾部 n 个值（不足则返回原切片）。
func LastN(v []float64, n int) []float64 {
	if n <= 0 || len(v) <= n {
		out := make([]float64, len(v))
		copy(out, v)
		return out
	}
	out := make([]float64, n)
	copy(out, v[len(v)-n:])
	return out
}
