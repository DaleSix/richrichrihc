package skill

import (
	"context"
	"testing"

	"github.com/richrichrihc/stock-agent/internal/market"
	"github.com/richrichrihc/stock-agent/internal/model"
)

func TestTechnicalSkill_OnRisingSeries(t *testing.T) {
	klines := make([]market.KLine, 80)
	price := 10.0
	for i := range klines {
		price *= 1.005
		klines[i] = market.KLine{
			Date: "2025-01-01", Open: price * 0.99, High: price * 1.01,
			Low: price * 0.98, Close: price, Volume: 1000 + int64(i),
		}
	}
	s := NewTechnicalSkill()
	out, err := s.Run(context.Background(), &Input{
		Stock:  model.Stock{Code: "sh600519"},
		KLines: klines,
		Quote:  &market.Quote{Price: price, TurnoverRate: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Score <= 0 {
		t.Errorf("expected positive score on rising series, got %v", out.Score)
	}
}

func TestTechnicalSkill_FallingSeries(t *testing.T) {
	klines := make([]market.KLine, 80)
	price := 100.0
	for i := range klines {
		price *= 0.995
		klines[i] = market.KLine{
			Date: "2025-01-01", Open: price * 1.01, High: price * 1.02,
			Low: price * 0.99, Close: price, Volume: 1000,
		}
	}
	s := NewTechnicalSkill()
	out, err := s.Run(context.Background(), &Input{
		Stock:  model.Stock{Code: "sh600519"},
		KLines: klines,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Score >= 0 {
		t.Errorf("expected negative score on falling series, got %v", out.Score)
	}
}

func TestRegistry_RunAll(t *testing.T) {
	reg := NewRegistry()
	reg.Register(NewTechnicalSkill())
	reg.Register(NewMomentumSkill())
	reg.Register(NewRiskSkill())
	reg.Register(NewValuationSkill())
	if len(reg.List()) != 4 {
		t.Fatalf("expected 4 skills, got %d", len(reg.List()))
	}
	klines := make([]market.KLine, 60)
	for i := range klines {
		klines[i] = market.KLine{Close: 10 + float64(i), High: 11 + float64(i), Low: 9 + float64(i), Volume: 1000}
	}
	runs := reg.RunAll(context.Background(), &Input{KLines: klines, Quote: &market.Quote{Price: 70, PE: 20, PB: 2}})
	if len(runs) != 4 {
		t.Errorf("expected 4 runs")
	}
}
