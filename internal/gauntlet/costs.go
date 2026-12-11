package gauntlet

import (
	"fmt"
	"sync"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
)

// RunCostSweep evaluates Net Sharpe concurrently across 9 round-trip cost levels (0..50 bps)
// and 3 execution delays (+0, +1, +2 extra bars) to find exact cost breakeven and signal decay.
func RunCostSweep(
	md *data.MarketData,
	strat engine.Strategy,
	params map[string]float64,
	baseCost engine.CostConfig,
	risk engine.RiskConfig,
	minBreakevenBps float64,
	evalStartIdx int,
) CostSweepAudit {
	bpsPoints := []float64{0, 5, 10, 15, 20, 25, 30, 40, 50}
	lag0 := make([]float64, len(bpsPoints))
	lag1 := make([]float64, len(bpsPoints))
	lag2 := make([]float64, len(bpsPoints))

	var wg sync.WaitGroup
	var annualTurn float64

	for lag := 0; lag <= 2; lag++ {
		for idx, bps := range bpsPoints {
			wg.Add(1)
			go func(lagVal, i int, bpsVal float64) {
				defer wg.Done()
				c := baseCost
				c.RoundTripBps = bpsVal
				c.ExtraLagBars = lagVal
				led := engine.RunBacktest(md, strat, params, c, risk, 0, md.Len(), false)
				// Compute metrics post-warmup (or on OOS if evalStartIdx > 0)
				start := evalStartIdx
				if start < 260 {
					start = 260
				}
				m := engine.ComputeMetrics(led.NetReturns[start:], led.Turnovers[start:])
				sr := round2(m.Sharpe)
				switch lagVal {
				case 0:
					lag0[i] = sr
					if i == 3 {
						annualTurn = round2(m.AnnualTurnover)
					}
				case 1:
					lag1[i] = sr
				case 2:
					lag2[i] = sr
				}
			}(lag, idx, bps)
		}
	}
	wg.Wait()

	breakeven := solveBreakeven(bpsPoints, lag0)

	// Estimate signal decay half-life from lag0 -> lag1 -> lag2 at 0 bps
	halfLife := "N/A (no net edge)"
	if lag0[0] > 0.1 {
		drop1 := 1.0 - (lag1[0] / lag0[0])
		if drop1 <= 0.04 {
			halfLife = "> 12 trading days"
		} else if drop1 >= 0.50 {
			halfLife = "< 1 trading day"
		} else {
			days := 0.693 / drop1
			halfLife = fmt.Sprintf("%.1f trading days", days)
		}
	}

	status := "PASS"
	if breakeven < minBreakevenBps {
		status = "FAIL"
	} else if breakeven < minBreakevenBps*1.35 {
		status = "WARN"
	}

	return CostSweepAudit{
		Status:         status,
		BpsPoints:      bpsPoints,
		Lag0:           lag0,
		Lag1:           lag1,
		Lag2:           lag2,
		BreakevenBps:   round2(breakeven),
		AnnualTurnover: annualTurn,
		HalfLifeLabel:  halfLife,
	}
}

func solveBreakeven(bps, sharpes []float64) float64 {
	if len(sharpes) == 0 || sharpes[0] <= 0 {
		return 0
	}
	for i := 0; i < len(sharpes)-1; i++ {
		if sharpes[i] > 0 && sharpes[i+1] <= 0 {
			t := sharpes[i] / (sharpes[i] - sharpes[i+1])
			return bps[i] + t*(bps[i+1]-bps[i])
		}
	}
	// Still positive at 50 bps — extrapolate capped at 80 bps
	lastSlope := (sharpes[0] - sharpes[len(sharpes)-1]) / (bps[len(bps)-1] - bps[0])
	if lastSlope > 1e-4 {
		est := bps[len(bps)-1] + sharpes[len(sharpes)-1]/lastSlope
		if est > 80 {
			return 80
		}
		return est
	}
	return 80
}
