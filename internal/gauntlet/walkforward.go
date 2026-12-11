package gauntlet

import (
	"fmt"
	"math"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
)

// RunWalkForward splits the backtest return series into 4 anchored/rolling IS->OOS folds
// plus the untouched final holdout period (2024-2026) to measure out-of-sample decay.
func RunWalkForward(md *data.MarketData, ledger *engine.RunLedger, holdoutIdx int, minRatio float64) WalkForwardAudit {
	rets := ledger.NetReturns
	turns := ledger.Turnovers
	T := len(rets)
	warmup := 260
	if holdoutIdx <= warmup+400 || holdoutIdx >= T-60 {
		holdoutIdx = int(float64(T) * 0.80)
	}

	preHoldoutLen := holdoutIdx - warmup
	foldSpan := preHoldoutLen / 5
	folds := make([]WalkForwardFold, 0, 5)

	var sumIS, sumOOS float64
	for f := 0; f < 4; f++ {
		isStart := warmup
		isEnd := warmup + (f+1)*foldSpan
		oosStart := isEnd
		oosEnd := isEnd + foldSpan
		if oosEnd > holdoutIdx {
			oosEnd = holdoutIdx
		}
		isM := engine.ComputeMetrics(rets[isStart:isEnd], turns[isStart:isEnd])
		oosM := engine.ComputeMetrics(rets[oosStart:oosEnd], turns[oosStart:oosEnd])
		sumIS += isM.Sharpe
		sumOOS += oosM.Sharpe
		folds = append(folds, WalkForwardFold{
			Label:     fmt.Sprintf("F%d", f+1),
			ISSharpe:  round2(isM.Sharpe),
			OOSSharpe: round2(oosM.Sharpe),
		})
	}

	// Final untouched holdout (2024-2026)
	isAll := engine.ComputeMetrics(rets[warmup:holdoutIdx], turns[warmup:holdoutIdx])
	oosHold := engine.ComputeMetrics(rets[holdoutIdx:], turns[holdoutIdx:])
	folds = append(folds, WalkForwardFold{
		Label:     "Holdout",
		ISSharpe:  round2(isAll.Sharpe),
		OOSSharpe: round2(oosHold.Sharpe),
	})

	avgIS := (sumIS/4.0 + isAll.Sharpe) / 2.0
	avgOOS := (sumOOS/4.0 + oosHold.Sharpe) / 2.0

	ratio := 0.0
	if avgIS > 0.05 {
		ratio = avgOOS / avgIS
	} else if avgOOS > 0 {
		ratio = 1.0
	}

	status := "PASS"
	note := "Out-of-sample Sharpe tracks in-sample performance across rolling folds and the locked 2024–2026 holdout."
	if ratio < minRatio || oosHold.Sharpe < 0.20 {
		status = "FAIL"
		note = "Severe out-of-sample decay detected: holdout or walk-forward Sharpe collapses relative to in-sample."
	} else if ratio < minRatio+0.15 || oosHold.Sharpe < 0.45 {
		status = "WARN"
		note = "Moderate out-of-sample decay observed; monitor live slippage and regime persistence closely."
	}

	return WalkForwardAudit{
		Status:        status,
		OOSISRatio:    round2(ratio),
		HoldoutSharpe: round2(oosHold.Sharpe),
		Folds:         folds,
		Note:          note,
	}
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}
