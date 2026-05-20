package market

import (
	"testing"
	"time"

	"github.com/richrichrihc/stock-agent/internal/model"
)

func TestNormalizeCode(t *testing.T) {
	cases := []struct {
		in     string
		code   string
		symbol string
		mkt    model.Market
		err    bool
	}{
		{"600519", "sh600519", "600519", model.MarketSH, false},
		{"SH600519", "sh600519", "600519", model.MarketSH, false},
		{"600519.SH", "sh600519", "600519", model.MarketSH, false},
		{"sh.600519", "sh600519", "600519", model.MarketSH, false},
		{"000001", "sz000001", "000001", model.MarketSZ, false},
		{"sz000001", "sz000001", "000001", model.MarketSZ, false},
		{"300750", "sz300750", "300750", model.MarketSZ, false},
		{"bj430047", "bj430047", "430047", model.MarketBJ, false},
		{"abc", "", "", "", true},
		{"60051", "", "", "", true},
	}
	for _, c := range cases {
		code, sym, mkt, err := NormalizeCode(c.in)
		if c.err {
			if err == nil {
				t.Errorf("expected error for %q, got %s", c.in, code)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: unexpected error: %v", c.in, err)
			continue
		}
		if code != c.code || sym != c.symbol || mkt != c.mkt {
			t.Errorf("%q: got (%s,%s,%s), want (%s,%s,%s)", c.in, code, sym, mkt, c.code, c.symbol, c.mkt)
		}
	}
}

func TestIsTradingTime(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	cases := []struct {
		when string
		want bool
	}{
		{"2026-05-19T09:35:00+08:00", true},
		{"2026-05-19T11:30:00+08:00", true},
		{"2026-05-19T12:00:00+08:00", false},
		{"2026-05-19T14:50:00+08:00", true},
		{"2026-05-19T15:30:00+08:00", false},
		{"2026-05-17T10:00:00+08:00", false}, // 周日
	}
	for _, c := range cases {
		ts, _ := time.Parse(time.RFC3339, c.when)
		if got := IsTradingTime(ts, loc); got != c.want {
			t.Errorf("%s -> got %v want %v", c.when, got, c.want)
		}
	}
}
