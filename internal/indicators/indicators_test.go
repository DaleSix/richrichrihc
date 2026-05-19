package indicators

import (
	"math"
	"testing"
)

func TestSMA(t *testing.T) {
	v := []float64{1, 2, 3, 4, 5}
	got := SMA(v, 3)
	want := []float64{0, 0, 2, 3, 4}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Errorf("SMA[%d]=%v want %v", i, got[i], want[i])
		}
	}
}

func TestEMA(t *testing.T) {
	v := []float64{1, 2, 3, 4, 5}
	got := EMA(v, 3)
	if len(got) != len(v) {
		t.Fatalf("len mismatch")
	}
	if got[0] != 1 {
		t.Errorf("EMA[0] should equal seed")
	}
	if got[len(got)-1] <= got[0] {
		t.Errorf("EMA should rise on monotonically increasing input")
	}
}

func TestRSIBounds(t *testing.T) {
	// 单调递增 -> RSI 应接近 100
	closes := make([]float64, 30)
	for i := range closes {
		closes[i] = float64(i + 1)
	}
	r := RSI(closes, 14)
	last := r[len(r)-1]
	if last < 90 || last > 100.01 {
		t.Errorf("RSI on rising series got %v", last)
	}
}

func TestMACD(t *testing.T) {
	closes := make([]float64, 60)
	for i := range closes {
		closes[i] = float64(i)
	}
	dif, dea, hist := MACD(closes, 12, 26, 9)
	if len(dif) != len(closes) || len(dea) != len(closes) || len(hist) != len(closes) {
		t.Fatalf("length mismatch")
	}
	if Last(dif) <= 0 {
		t.Errorf("DIF should be positive on rising series")
	}
}

func TestBollinger(t *testing.T) {
	closes := []float64{10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30}
	u, m, l := BollingerBands(closes, 20, 2)
	if u[len(u)-1] <= m[len(m)-1] || m[len(m)-1] <= l[len(l)-1] {
		t.Errorf("Bollinger ordering broken: %v %v %v", l[len(l)-1], m[len(m)-1], u[len(u)-1])
	}
}
