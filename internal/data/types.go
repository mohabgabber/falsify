package data

import (
	"fmt"
	"math"
	"time"
)

// Bar represents one daily OHLCV market observation for a symbol.
type Bar struct {
	Date   time.Time `json:"date"`
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume float64   `json:"volume"`
}

// InstrumentMeta describes a cached instrument in the local data vault.
type InstrumentMeta struct {
	Symbol      string `json:"symbol"`
	AssetClass  string `json:"asset_class"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	Bars        int    `json:"bars"`
	CorpActions string `json:"corp_actions"`
	Health      string `json:"health"`
	Source      string `json:"source"`
}

// MarketData stores aligned daily OHLCV bars for a universe of symbols.
type MarketData struct {
	Dates        []time.Time        // sorted ascending trading dates, len T
	Symbols      []string           // sorted symbols, len N
	Meta         []InstrumentMeta   // metadata per symbol
	Bars         map[string][]Bar   // symbol -> []Bar aligned to Dates
	CashRate     []float64          // annualized risk-free rate per bar (e.g., 0.04)
	BenchmarkIdx []float64          // 60/40 SPY/IEF total-return index normalized to 100
}

// Len returns the number of trading bars in the dataset.
func (m *MarketData) Len() int {
	return len(m.Dates)
}

// CloneWithFutureShock returns a deep copy of MarketData where all bars strictly
// after cutoffIdx (t > cutoffIdx) are shocked by shockMult. Used by the Look-Ahead
// Canary to prove that signals computed at t <= cutoffIdx never depend on future data.
func (m *MarketData) CloneWithFutureShock(cutoffIdx int, shockMult float64) *MarketData {
	out := &MarketData{
		Dates:        append([]time.Time(nil), m.Dates...),
		Symbols:      append([]string(nil), m.Symbols...),
		Meta:         append([]InstrumentMeta(nil), m.Meta...),
		Bars:         make(map[string][]Bar, len(m.Bars)),
		CashRate:     append([]float64(nil), m.CashRate...),
		BenchmarkIdx: append([]float64(nil), m.BenchmarkIdx...),
	}
	for sym, series := range m.Bars {
		cp := make([]Bar, len(series))
		copy(cp, series)
		for i := cutoffIdx + 1; i < len(cp); i++ {
			cp[i].Open *= shockMult
			cp[i].High *= shockMult
			cp[i].Low *= shockMult
			cp[i].Close *= shockMult
			if cp[i].Close < 0.01 {
				cp[i].Close = 0.01
				cp[i].Open = 0.01
				cp[i].High = 0.01
				cp[i].Low = 0.01
			}
		}
		out.Bars[sym] = cp
	}
	return out
}

// MarketView enforces strict causal access up to bar index CurrentIdx (inclusive).
// Strategies receiving a MarketView cannot see t+1 data unless they bypass it.
type MarketView struct {
	data       *MarketData
	currentIdx int
}

// NewMarketView creates a causally bounded view up to index t (inclusive).
func NewMarketView(data *MarketData, t int) MarketView {
	if t < 0 {
		t = 0
	}
	if t >= data.Len() {
		t = data.Len() - 1
	}
	return MarketView{data: data, currentIdx: t}
}

// Index returns the current bar index t.
func (v MarketView) Index() int { return v.currentIdx }

// Date returns the current bar's timestamp.
func (v MarketView) Date() time.Time { return v.data.Dates[v.currentIdx] }

// Symbols returns the universe symbol list.
func (v MarketView) Symbols() []string { return v.data.Symbols }

// CloseHistory returns the most recent n closes (up to and including currentIdx)
// for a given symbol. Returns nil if fewer than n bars exist.
func (v MarketView) CloseHistory(symbol string, n int) []float64 {
	if n <= 0 || v.currentIdx+1 < n {
		return nil
	}
	series := v.data.Bars[symbol]
	start := v.currentIdx - n + 1
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		out[i] = series[start+i].Close
	}
	return out
}

// CloseAt returns the closing price at bar index idx <= currentIdx.
// Panics if a strategy attempts to read idx > currentIdx.
func (v MarketView) CloseAt(symbol string, idx int) float64 {
	if idx > v.currentIdx {
		panic(fmt.Sprintf("causal violation: attempted to read future bar %d at t=%d", idx, v.currentIdx))
	}
	return v.data.Bars[symbol][idx].Close
}

// UnsafeFullData exposes the underlying dataset ONLY for demonstrating and testing
// look-ahead bias detection in leaky strategies. Normal strategies must never call this.
func (v MarketView) UnsafeFullData() *MarketData {
	return v.data
}

// Validate checks basic point-in-time data hygiene (monotonic dates, positive prices, no NaNs).
func Validate(m *MarketData) []string {
	var issues []string
	if len(m.Dates) < 2 {
		return []string{"dataset has fewer than 2 bars"}
	}
	for i := 1; i < len(m.Dates); i++ {
		if !m.Dates[i].After(m.Dates[i-1]) {
			issues = append(issues, fmt.Sprintf("non-monotonic date at index %d (%s)", i, m.Dates[i].Format("2006-01-02")))
			break
		}
	}
	for _, sym := range m.Symbols {
		series := m.Bars[sym]
		if len(series) != len(m.Dates) {
			issues = append(issues, fmt.Sprintf("%s length mismatch: %d vs %d", sym, len(series), len(m.Dates)))
			continue
		}
		for _, b := range series {
			if b.Open <= 0 || b.Close <= 0 || b.High <= 0 || b.Low <= 0 || math.IsNaN(b.Close) || math.IsInf(b.Close, 0) {
				issues = append(issues, fmt.Sprintf("%s invalid price at %s", sym, b.Date.Format("2006-01-02")))
				break
			}
		}
	}
	return issues
}
