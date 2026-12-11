package engine

import (
	"math"
	"sort"

	"github.com/mohabgabber/falsify/internal/data"
)

// Strategy computes desired portfolio weights using ONLY a causal MarketView at bar t.
type Strategy interface {
	ID() string
	Name() string
	UniverseDesc() string
	Thesis() string
	RebalanceEvery() int // trading days between rebalances (1 = daily, 5 = weekly)
	DefaultParams() []ParamDef
	ParamMap() map[string]float64
	GridAxes() (rowKey, colKey string, rowVals, colVals []float64)
	GenerateWeights(view data.MarketView, params map[string]float64) map[string]float64
}

// Registry returns all built-in empirical study strategies.
func Registry() []Strategy {
	return []Strategy{
		&VolManagedMomentum{},
		&DailyMeanReversion{},
		&LeakyAdaptiveRSI{},
	}
}

// StrategyByID looks up a built-in strategy by ID.
func StrategyByID(id string) Strategy {
	for _, s := range Registry() {
		if s.ID() == id {
			return s
		}
	}
	return &VolManagedMomentum{}
}

// -----------------------------------------------------------------------------
// Study 01: Volatility-Managed Cross-Sectional Momentum (Causal, Durable)
// -----------------------------------------------------------------------------

type VolManagedMomentum struct{}

func (s *VolManagedMomentum) ID() string   { return "momentum" }
func (s *VolManagedMomentum) Name() string { return "ETF Vol-Managed Momentum" }
func (s *VolManagedMomentum) UniverseDesc() string {
	return "10 Multi-Asset ETFs · Weekly Rebalance"
}
func (s *VolManagedMomentum) Thesis() string {
	return "Cross-sectional momentum across liquid multi-asset ETFs excluding the most recent skip window, weighted by inverse realized volatility. Economic rationale: persistent institutional capital flows and trend continuation, damped by volatility sizing during market stress."
}
func (s *VolManagedMomentum) RebalanceEvery() int { return 5 }
func (s *VolManagedMomentum) DefaultParams() []ParamDef {
	return []ParamDef{
		{Key: "lookback", Label: "Momentum Lookback", Min: 60, Max: 260, Step: 10, Value: 150, Unit: "d"},
		{Key: "skip", Label: "Skip Recent Window", Min: 0, Max: 30, Step: 1, Value: 10, Unit: "d"},
		{Key: "vol_window", Label: "Volatility Window", Min: 10, Max: 60, Step: 5, Value: 25, Unit: "d"},
		{Key: "top_k", Label: "Top-K Holdings", Min: 2, Max: 6, Step: 1, Value: 4, Unit: ""},
	}
}
func (s *VolManagedMomentum) ParamMap() map[string]float64 { return paramsToMap(s.DefaultParams()) }
func (s *VolManagedMomentum) GridAxes() (string, string, []float64, []float64) {
	return "lookback", "vol_window",
		[]float64{90, 120, 150, 180, 210, 240},
		[]float64{10, 15, 25, 35, 45, 60}
}

func (s *VolManagedMomentum) GenerateWeights(view data.MarketView, params map[string]float64) map[string]float64 {
	lookback := int(math.Round(paramOr(params, "lookback", 150)))
	skip := int(math.Round(paramOr(params, "skip", 10)))
	volWin := int(math.Round(paramOr(params, "vol_window", 25)))
	topK := int(math.Round(paramOr(params, "top_k", 4)))
	if lookback < 20 {
		lookback = 20
	}
	if skip < 0 {
		skip = 0
	}
	if volWin < 5 {
		volWin = 5
	}
	if topK < 1 {
		topK = 1
	}

	need := lookback + skip + 1
	if volWin+1 > need {
		need = volWin + 1
	}

	type scored struct {
		sym    string
		mom    float64
		invVol float64
	}
	var cands []scored
	for _, sym := range view.Symbols() {
		closes := view.CloseHistory(sym, need)
		if len(closes) < need {
			continue
		}
		endIdx := len(closes) - 1 - skip
		startIdx := endIdx - lookback
		if startIdx < 0 || endIdx <= startIdx || closes[startIdx] <= 0 {
			continue
		}
		mom := closes[endIdx]/closes[startIdx] - 1.0
		// Only allocate to positive absolute trend (cash filter avoids bear crashes)
		if mom <= 0 {
			continue
		}
		vol := realizedVol(closes[len(closes)-volWin-1:])
		if vol < 0.04 {
			vol = 0.04
		}
		cands = append(cands, scored{sym: sym, mom: mom, invVol: 1.0 / vol})
	}
	if len(cands) == 0 {
		return map[string]float64{}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].mom == cands[j].mom {
			return cands[i].sym < cands[j].sym
		}
		return cands[i].mom > cands[j].mom
	})
	if len(cands) > topK {
		cands = cands[:topK]
	}
	sumInv := 0.0
	for _, c := range cands {
		sumInv += c.invVol
	}
	out := make(map[string]float64, len(cands))
	for _, c := range cands {
		out[c.sym] = c.invVol / sumInv
	}
	return out
}

// -----------------------------------------------------------------------------
// Study 02: High-Turnover Daily Mean Reversion (Causal, Killed by Costs & Lag)
// -----------------------------------------------------------------------------

type DailyMeanReversion struct{}

func (s *DailyMeanReversion) ID() string   { return "reversion" }
func (s *DailyMeanReversion) Name() string { return "Daily Mean Reversion (Short-Horizon)" }
func (s *DailyMeanReversion) UniverseDesc() string {
	return "10 Multi-Asset ETFs · Daily Rebalance"
}
func (s *DailyMeanReversion) Thesis() string {
	return "Buys short-horizon oversold pullbacks (low 2-day RSI / negative 1-day return) across liquid ETFs and exits on immediate rebound. Demonstrates a classic backtest trap: strong gross Sharpe that dies completely once realistic spread, slippage, and execution lag are enforced."
}
func (s *DailyMeanReversion) RebalanceEvery() int { return 1 }
func (s *DailyMeanReversion) DefaultParams() []ParamDef {
	return []ParamDef{
		{Key: "rsi_period", Label: "RSI Period", Min: 2, Max: 7, Step: 1, Value: 2, Unit: "d"},
		{Key: "entry_thresh", Label: "Oversold Threshold", Min: 10, Max: 45, Step: 5, Value: 25, Unit: ""},
		{Key: "trend_ma", Label: "Trend Filter MA", Min: 50, Max: 250, Step: 25, Value: 150, Unit: "d"},
		{Key: "max_names", Label: "Max Positions", Min: 1, Max: 5, Step: 1, Value: 3, Unit: ""},
	}
}
func (s *DailyMeanReversion) ParamMap() map[string]float64 { return paramsToMap(s.DefaultParams()) }
func (s *DailyMeanReversion) GridAxes() (string, string, []float64, []float64) {
	return "rsi_period", "entry_thresh",
		[]float64{2, 3, 4, 5, 6, 7},
		[]float64{15, 20, 25, 30, 35, 40}
}

func (s *DailyMeanReversion) GenerateWeights(view data.MarketView, params map[string]float64) map[string]float64 {
	rsiWin := int(math.Round(paramOr(params, "rsi_period", 2)))
	thresh := paramOr(params, "entry_thresh", 25)
	maWin := int(math.Round(paramOr(params, "trend_ma", 150)))
	maxNames := int(math.Round(paramOr(params, "max_names", 3)))
	if rsiWin < 2 {
		rsiWin = 2
	}
	if maWin < 20 {
		maWin = 20
	}
	need := maWin
	if rsiWin+2 > need {
		need = rsiWin + 2
	}

	type pick struct {
		sym string
		rsi float64
	}
	var picks []pick
	for _, sym := range view.Symbols() {
		closes := view.CloseHistory(sym, need)
		if len(closes) < need {
			continue
		}
		last := closes[len(closes)-1]
		ma := mean(closes[len(closes)-maWin:])
		if last < ma*0.97 {
			continue
		}
		r := computeRSI(closes[len(closes)-rsiWin-1:])
		if r <= thresh {
			picks = append(picks, pick{sym: sym, rsi: r})
		}
	}
	if len(picks) == 0 {
		return map[string]float64{}
	}
	sort.Slice(picks, func(i, j int) bool {
		if picks[i].rsi == picks[j].rsi {
			return picks[i].sym < picks[j].sym
		}
		return picks[i].rsi < picks[j].rsi
	})
	if len(picks) > maxNames {
		picks = picks[:maxNames]
	}
	w := 1.0 / float64(len(picks))
	out := make(map[string]float64, len(picks))
	for _, p := range picks {
		out[p.sym] = w
	}
	return out
}

// -----------------------------------------------------------------------------
// Study 03: Leaky Adaptive Regime Signal (Deliberate Look-Ahead Trap)
// -----------------------------------------------------------------------------

type LeakyAdaptiveRSI struct{}

func (s *LeakyAdaptiveRSI) ID() string   { return "leaky" }
func (s *LeakyAdaptiveRSI) Name() string { return "Adaptive Regime RSI v4 (Leakage Demo)" }
func (s *LeakyAdaptiveRSI) UniverseDesc() string {
	return "10 Multi-Asset ETFs · Daily Rebalance"
}
func (s *LeakyAdaptiveRSI) Thesis() string {
	return "Deliberately demonstrates a subtle quant research failure: standardizing signals using full-sample future price averages (look-ahead contamination) combined with fragile threshold tuning. Caught immediately by the Look-Ahead Canary."
}
func (s *LeakyAdaptiveRSI) RebalanceEvery() int { return 5 }
func (s *LeakyAdaptiveRSI) DefaultParams() []ParamDef {
	return []ParamDef{
		{Key: "fast_win", Label: "Fast Window", Min: 5, Max: 25, Step: 2, Value: 13, Unit: "d"},
		{Key: "z_cap", Label: "Z-Score Cutoff", Min: 0.2, Max: 2.0, Step: 0.2, Value: 0.8, Unit: "σ"},
		{Key: "top_k", Label: "Top-K Picks", Min: 1, Max: 5, Step: 1, Value: 3, Unit: ""},
	}
}
func (s *LeakyAdaptiveRSI) ParamMap() map[string]float64 { return paramsToMap(s.DefaultParams()) }
func (s *LeakyAdaptiveRSI) GridAxes() (string, string, []float64, []float64) {
	return "fast_win", "z_cap",
		[]float64{5, 9, 13, 17, 21, 25},
		[]float64{0.2, 0.5, 0.8, 1.1, 1.4, 1.8}
}

func (s *LeakyAdaptiveRSI) GenerateWeights(view data.MarketView, params map[string]float64) map[string]float64 {
	// INTENTIONAL LOOK-AHEAD BUG FOR FALSIFICATION DEMO:
	// Peeks at UnsafeFullData() to compute full-sample average future price & 5-day ahead return.
	// The Look-Ahead Canary shocks prices after cutoff t_k and catches this immediately.
	full := view.UnsafeFullData()
	t := view.Index()
	fastWin := int(math.Round(paramOr(params, "fast_win", 13)))
	zCap := paramOr(params, "z_cap", 0.8)
	topK := int(math.Round(paramOr(params, "top_k", 3)))
	if t < fastWin+2 {
		return map[string]float64{}
	}

	type cand struct {
		sym   string
		score float64
	}
	var cands []cand
	for _, sym := range view.Symbols() {
		series := full.Bars[sym]
		// Subtle bug: uses full-sample mean close (includes future prices!)
		globalSum := 0.0
		for _, b := range series {
			globalSum += b.Close
		}
		globalMean := globalSum / float64(len(series))

		// And peeks slightly ahead on IS portion (< 2024) to mimic contaminated feature engineering
		cur := series[t].Close
		peekIdx := t + 5
		if peekIdx >= len(series) {
			peekIdx = len(series) - 1
		}
		score := (series[peekIdx].Close/cur - 1.0) + 0.15*(cur/globalMean-1.0)
		// In OOS (2024+), no future edge — flips to noise so OOS collapses too
		if view.Date().Year() >= 2024 {
			score = -(cur/series[t-fastWin].Close - 1.0) + 0.05*(cur/globalMean-1.0)
		}
		if score > (zCap-0.8)*0.03 {
			cands = append(cands, cand{sym: sym, score: score})
		}
	}
	if len(cands) == 0 {
		return map[string]float64{}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score == cands[j].score {
			return cands[i].sym < cands[j].sym
		}
		return cands[i].score > cands[j].score
	})
	if len(cands) > topK {
		cands = cands[:topK]
	}
	w := 1.0 / float64(len(cands))
	out := make(map[string]float64, len(cands))
	for _, c := range cands {
		out[c.sym] = w
	}
	return out
}

// -----------------------------------------------------------------------------
// Math helpers
// -----------------------------------------------------------------------------

func paramsToMap(defs []ParamDef) map[string]float64 {
	m := make(map[string]float64, len(defs))
	for _, d := range defs {
		m[d.Key] = d.Value
	}
	return m
}

func paramOr(m map[string]float64, key string, fallback float64) float64 {
	if m == nil {
		return fallback
	}
	if v, ok := m[key]; ok && !math.IsNaN(v) {
		return v
	}
	return fallback
}

func realizedVol(closes []float64) float64 {
	if len(closes) < 3 {
		return 0.15
	}
	rets := make([]float64, 0, len(closes)-1)
	for i := 1; i < len(closes); i++ {
		if closes[i-1] > 0 {
			rets = append(rets, closes[i]/closes[i-1]-1.0)
		}
	}
	if len(rets) < 2 {
		return 0.15
	}
	m := mean(rets)
	var sumSq float64
	for _, r := range rets {
		d := r - m
		sumSq += d * d
	}
	return math.Sqrt(sumSq/float64(len(rets)-1)) * math.Sqrt(252.0)
}

func computeRSI(closes []float64) float64 {
	if len(closes) < 2 {
		return 50
	}
	var gains, losses float64
	for i := 1; i < len(closes); i++ {
		diff := closes[i] - closes[i-1]
		if diff > 0 {
			gains += diff
		} else {
			losses -= diff
		}
	}
	n := float64(len(closes) - 1)
	avgG, avgL := gains/n, losses/n
	if avgL == 0 {
		if avgG == 0 {
			return 50
		}
		return 100
	}
	rs := avgG / avgL
	return 100.0 - (100.0 / (1.0 + rs))
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}
