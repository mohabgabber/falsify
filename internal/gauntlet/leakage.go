package gauntlet

import (
	"math"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
)

// RunLeakageCanary injects severe price shocks strictly after 4 cutoff dates and verifies
// that strategy weights computed at dates <= cutoff do not change by more than 1e-12.
func RunLeakageCanary(md *data.MarketData, strat engine.Strategy, params map[string]float64) LeakageAudit {
	T := md.Len()
	cutoffs := []struct {
		frac  float64
		mult  float64
		label string
	}{
		{0.35, 10.0, "+1000% @ t+1"},
		{0.55, 0.10, "-90% @ t+1"},
		{0.72, 10.0, "+1000% @ t+1"},
		{0.88, 0.10, "-90% @ t+1"},
	}

	rows := make([]CanaryRow, 0, len(cutoffs))
	overallMax := 0.0

	for _, c := range cutoffs {
		cutIdx := int(float64(T) * c.frac)
		if cutIdx < 260 {
			cutIdx = 260
		}
		if cutIdx >= T-10 {
			cutIdx = T - 10
		}
		shocked := md.CloneWithFutureShock(cutIdx, c.mult)

		// Compare signals at 10 probe indices <= cutIdx (including cutIdx itself)
		maxDelta := 0.0
		for probe := cutIdx - 45; probe <= cutIdx; probe += 5 {
			if probe < 260 {
				continue
			}
			wOrig := strat.GenerateWeights(data.NewMarketView(md, probe), params)
			wShock := strat.GenerateWeights(data.NewMarketView(shocked, probe), params)
			d := maxWeightDiff(wOrig, wShock)
			if d > maxDelta {
				maxDelta = d
			}
		}
		if maxDelta > overallMax {
			overallMax = maxDelta
		}
		rows = append(rows, CanaryRow{
			CutoffDate: md.Dates[cutIdx].Format("2006-01-02"),
			Shock:      c.label,
			MaxDelta:   maxDelta,
			Passed:     maxDelta <= 1e-12,
		})
	}

	status := "PASS"
	if overallMax > 1e-12 {
		status = "FAIL"
	}
	return LeakageAudit{
		Status:   status,
		MaxDelta: overallMax,
		Rows:     rows,
	}
}

func maxWeightDiff(a, b map[string]float64) float64 {
	maxD := 0.0
	for k, va := range a {
		if d := math.Abs(va - b[k]); d > maxD {
			maxD = d
		}
	}
	for k, vb := range b {
		if d := math.Abs(vb - a[k]); d > maxD {
			maxD = d
		}
	}
	return maxD
}
