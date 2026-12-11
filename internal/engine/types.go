package engine

import "time"

// ParamDef describes a configurable numeric parameter exposed in the desktop UI.
type ParamDef struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Step  float64 `json:"step"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

// CostConfig defines trading frictions and execution lag.
type CostConfig struct {
	RoundTripBps float64 `json:"round_trip_bps"` // total round-trip bps (commission + spread/impact)
	CommShare    float64 `json:"comm_share"`     // fraction of friction attributable to commissions (default 0.2)
	BorrowAnnual float64 `json:"borrow_annual"`  // annualized short borrow rate (e.g., 0.015)
	ExtraLagBars int     `json:"extra_lag_bars"` // 0 = next bar (t+1), 1 = t+2, 2 = t+3
}

// RiskConfig controls portfolio-level risk management overlays.
type RiskConfig struct {
	VolTargetEnabled bool    `json:"vol_target_enabled"`
	TargetVolAnnual  float64 `json:"target_vol_annual"` // e.g., 0.10
	DDBreakerEnabled bool    `json:"dd_breaker_enabled"`
	DDTrigger        float64 `json:"dd_trigger"`        // e.g., -0.10 (cut exposure 50%)
	TurnoverBufOn    bool    `json:"turnover_buf_on"`
	TurnoverBuffer   float64 `json:"turnover_buffer"`   // e.g., 0.02 (ignore weight deltas < 2%)
	MaxGross         float64 `json:"max_gross"`         // e.g., 1.25
}

// Trade records an executed rebalance fill at t+1.
type Trade struct {
	Date        string  `json:"date"`
	Symbol      string  `json:"symbol"`
	Side        string  `json:"side"`
	TargetWt    float64 `json:"target_wt"`
	DeltaWt     float64 `json:"delta_wt"`
	FillPrice   float64 `json:"fill_price"`
	FrictionUSD float64 `json:"friction_usd"`
	EstPnLUSD   float64 `json:"est_pnl_usd"`
}

// EquityPoint is a sampled point for charting.
type EquityPoint struct {
	Date      string  `json:"date"`
	Gross     float64 `json:"gross"`
	Net       float64 `json:"net"`
	Overlay   float64 `json:"overlay"`
	Bench     float64 `json:"bench"`
	DDNet     float64 `json:"dd_net"`
	DDOverlay float64 `json:"dd_overlay"`
}

// Metrics summarizes performance and distribution statistics over a slice of daily returns.
type Metrics struct {
	Sharpe         float64 `json:"sharpe"`
	CAGR           float64 `json:"cagr"`
	AnnVol         float64 `json:"ann_vol"`
	MaxDrawdown    float64 `json:"max_drawdown"`
	HitRate        float64 `json:"hit_rate"`
	AnnualTurnover float64 `json:"annual_turnover"`
	Skewness       float64 `json:"skewness"`
	Kurtosis       float64 `json:"kurtosis"`
	CVaR95         float64 `json:"cvar_95"`
	TotalReturn    float64 `json:"total_return"`
}

// WaterfallItem represents one component of annualized PnL attribution.
type WaterfallItem struct {
	Label string  `json:"label"`
	Value float64 `json:"value"` // annualized percentage points
	Type  string  `json:"type"`  // pos, neg, net
}

// RunLedger stores the complete daily accounting trace of one backtest run.
type RunLedger struct {
	Dates        []time.Time
	GrossReturns []float64
	NetReturns   []float64
	GrossEquity  []float64
	NetEquity    []float64
	Drawdown     []float64
	Turnovers    []float64
	Weights      []map[string]float64
	Trades       []Trade
	AssetPnL     map[string]float64
	CommDragAnn  float64
	SpreadDragAnn float64
	BorrowDragAnn float64
	CashYieldAnn  float64
	GrossMetrics Metrics
	NetMetrics   Metrics
}
