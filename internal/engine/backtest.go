package engine

import (
	"math"
	"sort"
	"time"

	"github.com/mohabgabber/falsify/internal/data"
)

const notionalUSD = 100000.0

// RunBacktest executes a strategy over [startIdx, endIdx) with strict causal next-bar fills,
// explicit cost/spread/borrow/cash accounting, and optional risk overlay.
func RunBacktest(
	md *data.MarketData,
	strat Strategy,
	params map[string]float64,
	cost CostConfig,
	risk RiskConfig,
	startIdx, endIdx int,
	recordTrades bool,
) *RunLedger {
	T := md.Len()
	if startIdx < 0 {
		startIdx = 0
	}
	if endIdx <= 0 || endIdx > T {
		endIdx = T
	}
	if endIdx-startIdx < 5 {
		return &RunLedger{}
	}

	span := endIdx - startIdx
	commShare := cost.CommShare
	if commShare <= 0 || commShare >= 1 {
		commShare = 0.20
	}
	oneWayBps := (cost.RoundTripBps / 2.0) / 10000.0
	extraLag := cost.ExtraLagBars
	if extraLag < 0 {
		extraLag = 0
	}
	rebalEvery := strat.RebalanceEvery()
	if rebalEvery < 1 {
		rebalEvery = 1
	}

	grossRets := make([]float64, span)
	netRets := make([]float64, span)
	grossEq := make([]float64, span)
	netEq := make([]float64, span)
	dd := make([]float64, span)
	turnovers := make([]float64, span)
	weightsHist := make([]map[string]float64, span)
	dates := make([]time.Time, span)
	assetPnL := make(map[string]float64, len(md.Symbols))
	var trades []Trade

	// Pending queue for execution lag: pendingQueue[0] becomes active on the next bar.
	queueLen := extraLag + 1
	pendingQueue := make([]map[string]float64, queueLen)
	activeWeights := map[string]float64{}
	lastRawTarget := map[string]float64{}

	gEq := 100.0
	nEq := 100.0
	peakNet := 100.0
	var totalComm, totalSpread, totalBorrow, totalCash float64

	for step := 0; step < span; step++ {
		t := startIdx + step
		dates[step] = md.Dates[t]

		// 1. Apply any order scheduled to fill at bar t open (decided at t - 1 - extraLag)
		var turnover float64
		if pendingQueue[0] != nil {
			nextW := pendingQueue[0]
			nextW = ApplyRiskOverlay(nextW, activeWeights, netRets[:step], (nEq/peakNet - 1.0), risk)

			// Compute one-way turnover & optionally log trades
			allSyms := unionKeys(activeWeights, nextW)
			for _, sym := range allSyms {
				dw := nextW[sym] - activeWeights[sym]
				absDW := math.Abs(dw)
				turnover += absDW
				if recordTrades && absDW >= 0.005 {
					side := "BUY"
					if dw < 0 {
						if nextW[sym] == 0 {
							side = "SELL"
						} else {
							side = "REDUCE"
						}
					}
					px := md.Bars[sym][t].Open
					fricUSD := absDW * notionalUSD * oneWayBps
					estPnL := 0.0
					if t+1 < T {
						estPnL = dw * notionalUSD * (md.Bars[sym][t+1].Close/px - 1.0)
					}
					trades = append(trades, Trade{
						Date:        md.Dates[t].Format("2006-01-02"),
						Symbol:      sym,
						Side:        side,
						TargetWt:    round1(nextW[sym] * 100.0),
						DeltaWt:     round1(dw * 100.0),
						FillPrice:   px,
						FrictionUSD: math.Round(fricUSD*100) / 100,
						EstPnLUSD:   math.Round(estPnL),
					})
				}
			}
			activeWeights = nextW
		}

		// Shift lag queue
		for q := 0; q < queueLen-1; q++ {
			pendingQueue[q] = pendingQueue[q+1]
		}
		pendingQueue[queueLen-1] = nil

		// 2. Realize bar t return on activeWeights
		var gRet, grossExp, shortExp float64
		if t > 0 {
			for sym, w := range activeWeights {
				prevC := md.Bars[sym][t-1].Close
				curC := md.Bars[sym][t].Close
				if prevC > 0 {
					contrib := w * (curC/prevC - 1.0)
					gRet += contrib
					assetPnL[sym] += contrib
				}
				grossExp += math.Abs(w)
				if w < 0 {
					shortExp += -w
				}
			}
		}

		// Friction & financing accounting
		commCost := turnover * oneWayBps * commShare
		spreadCost := turnover * oneWayBps * (1.0 - commShare)
		borrowCost := shortExp * (cost.BorrowAnnual / 252.0)
		uninvested := math.Max(0.0, 1.0-grossExp)
		cashYield := uninvested * (md.CashRate[t] / 252.0)

		nRet := gRet - commCost - spreadCost - borrowCost + cashYield

		totalComm += commCost
		totalSpread += spreadCost
		totalBorrow += borrowCost
		totalCash += cashYield

		gEq *= 1.0 + gRet
		nEq *= 1.0 + nRet
		if nEq > peakNet {
			peakNet = nEq
		}

		grossRets[step] = gRet
		netRets[step] = nRet
		grossEq[step] = gEq
		netEq[step] = nEq
		dd[step] = (nEq/peakNet - 1.0) * 100.0
		turnovers[step] = turnover
		weightsHist[step] = cloneMap(activeWeights)

		// 3. After bar t closes, generate next target weights strictly using MarketView(t)
		if step%rebalEvery == 0 {
			view := data.NewMarketView(md, t)
			lastRawTarget = strat.GenerateWeights(view, params)
			pendingQueue[queueLen-1] = cloneMap(lastRawTarget)
		}
	}

	years := float64(span) / 252.0
	if years < 1e-6 {
		years = 1.0
	}

	// Keep most recent 40 trades (newest first) for clean UI rendering
	if len(trades) > 40 {
		trades = trades[len(trades)-40:]
	}
	for i, j := 0, len(trades)-1; i < j; i, j = i+1, j-1 {
		trades[i], trades[j] = trades[j], trades[i]
	}

	return &RunLedger{
		Dates:         dates,
		GrossReturns:  grossRets,
		NetReturns:    netRets,
		GrossEquity:   grossEq,
		NetEquity:     netEq,
		Drawdown:      dd,
		Turnovers:     turnovers,
		Weights:       weightsHist,
		Trades:        trades,
		AssetPnL:      assetPnL,
		CommDragAnn:   (totalComm / years) * 100.0,
		SpreadDragAnn: (totalSpread / years) * 100.0,
		BorrowDragAnn: (totalBorrow / years) * 100.0,
		CashYieldAnn:  (totalCash / years) * 100.0,
		GrossMetrics:  ComputeMetrics(grossRets, turnovers),
		NetMetrics:    ComputeMetrics(netRets, turnovers),
	}
}

// ComputeMetrics computes annualized risk/return & higher-moment statistics from daily returns.
func ComputeMetrics(rets []float64, turnovers []float64) Metrics {
	n := len(rets)
	if n < 2 {
		return Metrics{}
	}
	eq := 1.0
	peak := 1.0
	maxDD := 0.0
	wins := 0
	activeDays := 0
	sum := 0.0

	for _, r := range rets {
		sum += r
		eq *= 1.0 + r
		if eq > peak {
			peak = eq
		}
		dd := eq/peak - 1.0
		if dd < maxDD {
			maxDD = dd
		}
		if r != 0 {
			activeDays++
			if r > 0 {
				wins++
			}
		}
	}

	m := sum / float64(n)
	var m2, m3, m4 float64
	for _, r := range rets {
		d := r - m
		d2 := d * d
		m2 += d2
		m3 += d2 * d
		m4 += d2 * d2
	}
	variance := m2 / float64(n-1)
	std := math.Sqrt(variance)

	annVol := std * math.Sqrt(252.0)
	sharpe := 0.0
	if std > 1e-12 {
		sharpe = (m / std) * math.Sqrt(252.0)
	}
	years := float64(n) / 252.0
	cagr := 0.0
	if eq > 0 && years > 0 {
		cagr = math.Pow(eq, 1.0/years) - 1.0
	}
	hitRate := 0.0
	if activeDays > 0 {
		hitRate = float64(wins) / float64(activeDays)
	}

	skew, kurt := 0.0, 3.0
	if variance > 1e-18 {
		vPop := m2 / float64(n)
		sdPop := math.Sqrt(vPop)
		skew = (m3 / float64(n)) / (sdPop * sdPop * sdPop)
		kurt = (m4 / float64(n)) / (vPop * vPop)
	}

	// 95% daily CVaR (Expected Shortfall)
	sorted := append([]float64(nil), rets...)
	sort.Float64s(sorted)
	tailCount := int(math.Max(1, math.Floor(float64(n)*0.05)))
	cvarSum := 0.0
	for i := 0; i < tailCount; i++ {
		cvarSum += sorted[i]
	}
	cvar95 := cvarSum / float64(tailCount)

	annTurn := 0.0
	if len(turnovers) > 0 && years > 0 {
		totTurn := 0.0
		for _, tv := range turnovers {
			totTurn += tv
		}
		annTurn = totTurn / years
	}

	return Metrics{
		Sharpe:         sharpe,
		CAGR:           cagr * 100.0,
		AnnVol:         annVol * 100.0,
		MaxDrawdown:    maxDD * 100.0,
		HitRate:        hitRate * 100.0,
		AnnualTurnover: annTurn * 100.0,
		Skewness:       skew,
		Kurtosis:       kurt,
		CVaR95:         cvar95 * 100.0,
		TotalReturn:    (eq - 1.0) * 100.0,
	}
}

func unionKeys(a, b map[string]float64) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		seen[k] = struct{}{}
	}
	for k := range b {
		seen[k] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func cloneMap(src map[string]float64) map[string]float64 {
	if src == nil {
		return map[string]float64{}
	}
	dst := make(map[string]float64, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
