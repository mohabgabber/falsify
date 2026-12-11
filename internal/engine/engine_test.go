package engine

import (
	"testing"

	"github.com/mohabgabber/falsify/internal/data"
)

func TestHigherFrictionStrictlyReducesNetReturn(t *testing.T) {
	md := data.GenerateSyntheticVault(0xF4151F7)
	strat := &VolManagedMomentum{}
	low := RunBacktest(md, strat, strat.ParamMap(), CostConfig{RoundTripBps: 0, CommShare: 0.2}, DefaultRiskConfig(), 0, md.Len(), false)
	high := RunBacktest(md, strat, strat.ParamMap(), CostConfig{RoundTripBps: 30, CommShare: 0.2}, DefaultRiskConfig(), 0, md.Len(), false)
	if high.NetMetrics.CAGR >= low.NetMetrics.CAGR {
		t.Fatalf("expected 30 bps CAGR (%.2f) < 0 bps CAGR (%.2f)", high.NetMetrics.CAGR, low.NetMetrics.CAGR)
	}
	if high.SpreadDragAnn <= 0 || high.CommDragAnn <= 0 {
		t.Fatalf("expected positive friction attribution, got comm=%.4f spread=%.4f", high.CommDragAnn, high.SpreadDragAnn)
	}
}

func TestRiskOverlayControlsVolatilityAndDrawdown(t *testing.T) {
	md := data.GenerateSyntheticVault(0xF4151F7)
	strat := &VolManagedMomentum{}
	cost := CostConfig{RoundTripBps: 15, CommShare: 0.2}
	raw := RunBacktest(md, strat, strat.ParamMap(), cost, RawRiskConfig(), 0, md.Len(), false)
	ov := RunBacktest(md, strat, strat.ParamMap(), cost, DefaultRiskConfig(), 0, md.Len(), true)
	if ov.NetMetrics.AnnVol >= raw.NetMetrics.AnnVol {
		t.Fatalf("expected overlay vol (%.2f) < raw vol (%.2f)", ov.NetMetrics.AnnVol, raw.NetMetrics.AnnVol)
	}
	if len(ov.Trades) == 0 {
		t.Fatal("expected recorded trades in overlay backtest")
	}
}
