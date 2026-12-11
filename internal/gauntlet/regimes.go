package gauntlet

import (
	"fmt"
	"sort"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
)

// RunRegimesAudit evaluates Leave-One-Out concentration stress (dropping best 1% days,
// best single asset, and best calendar year) plus performance across named macro regimes.
func RunRegimesAudit(md *data.MarketData, ledger *engine.RunLedger, evalStartIdx int) RegimesAudit {
	start := evalStartIdx
	if start < 260 {
		start = 260
	}
	rets := ledger.NetReturns[start:]
	dates := ledger.Dates[start:]
	baseM := engine.ComputeMetrics(rets, nil)

	// 1. Drop best 1% trading days
	type idxRet struct {
		i int
		r float64
	}
	ranked := make([]idxRet, len(rets))
	for i, r := range rets {
		ranked[i] = idxRet{i: i, r: r}
	}
	sort.Slice(ranked, func(a, b int) bool { return ranked[a].r > ranked[b].r })
	dropN := len(rets) / 100
	if dropN < 1 {
		dropN = 1
	}
	dropped := make(map[int]bool, dropN)
	for k := 0; k < dropN; k++ {
		dropped[ranked[k].i] = true
	}
	noTop1 := make([]float64, 0, len(rets)-dropN)
	for i, r := range rets {
		if !dropped[i] {
			noTop1 = append(noTop1, r)
		}
	}
	mNoTop1 := engine.ComputeMetrics(noTop1, nil)

	// 2. Drop best single contributing asset
	bestSym := ""
	bestAssetSum := -1e9
	for sym, pnl := range ledger.AssetPnL {
		if pnl > bestAssetSum {
			bestAssetSum = pnl
			bestSym = sym
		}
	}
	noBestAsset := make([]float64, len(rets))
	for i := range rets {
		t := start + i
		adj := rets[i]
		if bestSym != "" && t > 0 {
			if w, ok := ledger.Weights[t][bestSym]; ok && w != 0 {
				prevC := md.Bars[bestSym][t-1].Close
				curC := md.Bars[bestSym][t].Close
				if prevC > 0 {
					adj -= w * (curC/prevC - 1.0)
				}
			}
		}
		noBestAsset[i] = adj
	}
	mNoBestAsset := engine.ComputeMetrics(noBestAsset, nil)

	// 3. Drop best calendar year
	yearSums := map[int]float64{}
	for i, r := range rets {
		yearSums[dates[i].Year()] += r
	}
	bestYear := 0
	bestYrSum := -1e9
	for y, sum := range yearSums {
		if sum > bestYrSum {
			bestYrSum = sum
			bestYear = y
		}
	}
	noBestYear := make([]float64, 0, len(rets))
	for i, r := range rets {
		if dates[i].Year() != bestYear {
			noBestYear = append(noBestYear, r)
		}
	}
	mNoBestYear := engine.ComputeMetrics(noBestYear, nil)

	assetLabel := "Drop Best Asset"
	if bestSym != "" {
		assetLabel = fmt.Sprintf("Drop Best Asset (%s)", bestSym)
	}
	yearLabel := "Drop Best Calendar Year"
	if bestYear > 0 {
		yearLabel = fmt.Sprintf("Drop Best Year (%d)", bestYear)
	}

	loo := []LOOItem{
		{Label: "Full Baseline (Net)", Sharpe: round2(baseM.Sharpe)},
		{Label: "Drop Best 1% Trading Days", Sharpe: round2(mNoTop1.Sharpe)},
		{Label: assetLabel, Sharpe: round2(mNoBestAsset.Sharpe)},
		{Label: yearLabel, Sharpe: round2(mNoBestYear.Sharpe)},
	}

	// 4. Named historical regimes
	slices := []struct {
		name   string
		period string
		match  func(y, m int) bool
	}{
		{"Low-Vol Expansion", "2013–2017", func(y, _ int) bool { return y >= 2013 && y <= 2017 }},
		{"2020 COVID Shock", "Feb–May 2020", func(y, m int) bool { return y == 2020 && m >= 2 && m <= 5 }},
		{"2022 Rate Hike Bear", "Jan–Dec 2022", func(y, _ int) bool { return y == 2022 }},
		{"Locked Holdout", "2024–2026", func(y, _ int) bool { return y >= 2024 }},
	}

	var regimes []RegimeRow
	for _, sl := range slices {
		var sub []float64
		for i, dt := range ledger.Dates {
			if i < 260 {
				continue
			}
			if sl.match(dt.Year(), int(dt.Month())) {
				sub = append(sub, ledger.NetReturns[i])
			}
		}
		if len(sub) < 5 {
			continue
		}
		rm := engine.ComputeMetrics(sub, nil)
		regimes = append(regimes, RegimeRow{
			Name:    sl.name,
			Period:  sl.period,
			NetRet:  round2(rm.TotalReturn),
			Sharpe:  round2(rm.Sharpe),
			MaxDD:   round2(rm.MaxDrawdown),
			HitRate: round2(rm.HitRate),
		})
	}

	status := "PASS"
	if baseM.Sharpe <= 0.1 || mNoTop1.Sharpe < 0.0 || mNoBestYear.Sharpe < 0.15 {
		status = "FAIL"
	} else if mNoTop1.Sharpe < baseM.Sharpe*0.45 || mNoBestAsset.Sharpe < baseM.Sharpe*0.50 {
		status = "WARN"
	}

	return RegimesAudit{
		Status:  status,
		LOO:     loo,
		Regimes: regimes,
	}
}
