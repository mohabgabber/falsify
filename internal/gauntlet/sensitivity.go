package gauntlet

import (
	"fmt"
	"math"
	"sync"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
)

// RunParameterSensitivity sweeps a 6x6 2D grid around the strategy's primary parameter axes
// concurrently across goroutines and computes the plateau stability percentage.
func RunParameterSensitivity(
	md *data.MarketData,
	strat engine.Strategy,
	baseParams map[string]float64,
	cost engine.CostConfig,
	risk engine.RiskConfig,
	minSharpe float64,
	minPlateauPct float64,
	evalStartIdx int,
) HeatmapAudit {
	rowKey, colKey, rowVals, colVals := strat.GridAxes()
	R, C := len(rowVals), len(colVals)
	grid := make([][]float64, R)
	rowLabels := make([]string, R)
	colLabels := make([]string, C)

	for r, rv := range rowVals {
		grid[r] = make([]float64, C)
		rowLabels[r] = formatAxisVal(rowKey, rv)
	}
	for c, cv := range colVals {
		colLabels[c] = formatAxisVal(colKey, cv)
	}

	selR := closestIdx(rowVals, baseParams[rowKey])
	selC := closestIdx(colVals, baseParams[colKey])

	start := evalStartIdx
	if start < 260 {
		start = 260
	}

	var wg sync.WaitGroup
	for r := 0; r < R; r++ {
		for c := 0; c < C; c++ {
			wg.Add(1)
			go func(ri, ci int) {
				defer wg.Done()
				p := make(map[string]float64, len(baseParams))
				for k, v := range baseParams {
					p[k] = v
				}
				p[rowKey] = rowVals[ri]
				p[colKey] = colVals[ci]
				led := engine.RunBacktest(md, strat, p, cost, risk, 0, md.Len(), false)
				m := engine.ComputeMetrics(led.NetReturns[start:], led.Turnovers[start:])
				grid[ri][ci] = round2(m.Sharpe)
			}(r, c)
		}
	}
	wg.Wait()

	passing := 0
	total := R * C
	for r := 0; r < R; r++ {
		for c := 0; c < C; c++ {
			if grid[r][c] >= minSharpe {
				passing++
			}
		}
	}
	plateauPct := 0.0
	if total > 0 {
		plateauPct = (float64(passing) / float64(total)) * 100.0
	}

	status := "PASS"
	if plateauPct < minPlateauPct {
		status = "FAIL"
	} else if plateauPct < minPlateauPct+15.0 {
		status = "WARN"
	}

	return HeatmapAudit{
		Status:       status,
		RowAxis:      rowKey,
		ColAxis:      colKey,
		RowLabels:    rowLabels,
		ColLabels:    colLabels,
		SelectedRow:  selR,
		SelectedCol:  selC,
		Values:       grid,
		PassingCells: passing,
		TotalCells:   total,
		PlateauPct:   round2(plateauPct),
	}
}

func formatAxisVal(key string, v float64) string {
	if v == math.Trunc(v) {
		switch key {
		case "lookback", "vol_window", "fast_win":
			return fmt.Sprintf("%dd", int(v))
		case "rsi_period":
			return fmt.Sprintf("RSI %d", int(v))
		case "entry_thresh":
			return fmt.Sprintf("T=%d", int(v))
		default:
			return fmt.Sprintf("%d", int(v))
		}
	}
	return fmt.Sprintf("%.1f", v)
}

func closestIdx(vals []float64, target float64) int {
	best := 0
	bestD := math.Abs(vals[0] - target)
	for i := 1; i < len(vals); i++ {
		if d := math.Abs(vals[i] - target); d < bestD {
			best = i
			bestD = d
		}
	}
	return best
}
