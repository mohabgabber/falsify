package gauntlet

import "github.com/mohabgabber/falsify/internal/engine"

// KillCriteria holds pre-registered rejection thresholds. Any FAIL disqualifies the strategy.
type KillCriteria struct {
	MinNetSharpe   float64 `json:"min_net_sharpe"`    // e.g., 0.50
	MinOOSRatio    float64 `json:"min_oos_ratio"`     // e.g., 0.50
	MinBreakevenBp float64 `json:"min_breakeven_bps"` // e.g., 15.0
	MinPlateauPct  float64 `json:"min_plateau_pct"`   // e.g., 55.0
	MaxDrawdownPct float64 `json:"max_drawdown_pct"`  // e.g., 18.0 (positive magnitude)
	MinDSR         float64 `json:"min_dsr"`           // e.g., 0.50
	NumTrials      int     `json:"num_trials"`        // researcher trial count for DSR penalty
}

// DefaultKillCriteria returns disciplined pre-registered kill thresholds.
func DefaultKillCriteria() KillCriteria {
	return KillCriteria{
		MinNetSharpe:   0.50,
		MinOOSRatio:    0.50,
		MinBreakevenBp: 15.0,
		MinPlateauPct:  55.0,
		MaxDrawdownPct: 20.0,
		MinDSR:         0.50,
		NumTrials:      12,
	}
}

// RunRequest parameterizes a full gauntlet execution from CLI or desktop UI.
type RunRequest struct {
	StudyID string             `json:"study_id"`
	Params  map[string]float64 `json:"params"`
	Cost    engine.CostConfig  `json:"cost"`
	Risk    engine.RiskConfig  `json:"risk"`
	Kills   KillCriteria       `json:"kills"`
}

// AuditCard is one row in the 7-Audit Scorecard.
type AuditCard struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"` // PASS, WARN, FAIL
	Metric  string `json:"metric"`
	Screen  string `json:"screen"`
	Details string `json:"details"`
}

// KillCheck evaluates one pre-registered threshold.
type KillCheck struct {
	Rule   string `json:"rule"`
	Actual string `json:"actual"`
	Status string `json:"status"` // PASS, FAIL
}

// CanaryRow records one future-shock look-ahead check.
type CanaryRow struct {
	CutoffDate string  `json:"cutoff_date"`
	Shock      string  `json:"shock"`
	MaxDelta   float64 `json:"max_delta"`
	Passed     bool    `json:"passed"`
}

// LeakageAudit summarizes the Look-Ahead Canary.
type LeakageAudit struct {
	Status   string      `json:"status"`
	MaxDelta float64     `json:"max_delta"`
	Rows     []CanaryRow `json:"rows"`
}

// WalkForwardFold holds IS vs OOS Sharpe for one rolling or holdout split.
type WalkForwardFold struct {
	Label     string  `json:"label"`
	ISSharpe  float64 `json:"is_sharpe"`
	OOSSharpe float64 `json:"oos_sharpe"`
}

// WalkForwardAudit summarizes out-of-sample decay.
type WalkForwardAudit struct {
	Status        string            `json:"status"`
	OOSISRatio    float64           `json:"oos_is_ratio"`
	HoldoutSharpe float64           `json:"holdout_sharpe"`
	Folds         []WalkForwardFold `json:"folds"`
	Note          string            `json:"note"`
}

// CostSweepAudit stores Net Sharpe across bps levels and execution lags.
type CostSweepAudit struct {
	Status         string    `json:"status"`
	BpsPoints      []float64 `json:"bps_points"`
	Lag0           []float64 `json:"lag0"`
	Lag1           []float64 `json:"lag1"`
	Lag2           []float64 `json:"lag2"`
	BreakevenBps   float64   `json:"breakeven_bps"`
	AnnualTurnover float64   `json:"annual_turnover"`
	HalfLifeLabel  string    `json:"half_life_label"`
}

// HeatmapAudit holds the 2D parameter plateau grid.
type HeatmapAudit struct {
	Status       string      `json:"status"`
	RowAxis      string      `json:"row_axis"`
	ColAxis      string      `json:"col_axis"`
	RowLabels    []string    `json:"row_labels"`
	ColLabels    []string    `json:"col_labels"`
	SelectedRow  int         `json:"selected_row"`
	SelectedCol  int         `json:"selected_col"`
	Values       [][]float64 `json:"values"`
	PassingCells int         `json:"passing_cells"`
	TotalCells   int         `json:"total_cells"`
	PlateauPct   float64     `json:"plateau_pct"`
}

// StatsAudit holds Deflated Sharpe, stationary block bootstrap CI, and placebo test.
type StatsAudit struct {
	Status      string  `json:"status"`
	DSR         float64 `json:"dsr"`
	NumTrials   int     `json:"num_trials"`
	CILow       float64 `json:"ci_low"`
	CIMid       float64 `json:"ci_mid"`
	CIHigh      float64 `json:"ci_high"`
	PlaceboPVal float64 `json:"placebo_pval"`
	Skewness    float64 `json:"skewness"`
	Kurtosis    float64 `json:"kurtosis"`
}

// LOOItem records leave-one-out concentration stress.
type LOOItem struct {
	Label  string  `json:"label"`
	Sharpe float64 `json:"sharpe"`
}

// RegimeRow summarizes strategy behavior during a named historical regime.
type RegimeRow struct {
	Name    string  `json:"name"`
	Period  string  `json:"period"`
	NetRet  float64 `json:"net_ret"`
	Sharpe  float64 `json:"sharpe"`
	MaxDD   float64 `json:"max_dd"`
	HitRate float64 `json:"hit_rate"`
}

// RegimesAudit bundles leave-one-out and regime slices.
type RegimesAudit struct {
	Status  string      `json:"status"`
	LOO     []LOOItem   `json:"loo"`
	Regimes []RegimeRow `json:"regimes"`
}

// VerdictReport is the complete structured output returned to the desktop UI & dossier exporter.
type VerdictReport struct {
	StudyID         string                 `json:"study_id"`
	StudyName       string                 `json:"study_name"`
	UniverseDesc    string                 `json:"universe_desc"`
	Thesis          string                 `json:"thesis"`
	Verdict         string                 `json:"verdict"` // SURVIVED, FRAGILE, FALSIFIED
	Ruling          string                 `json:"ruling"`
	ElapsedMs       float64                `json:"elapsed_ms"`
	WorkersUsed     int                    `json:"workers_used"`
	CostBps         float64                `json:"cost_bps"`
	HoldoutStartIdx int                    `json:"holdout_start_idx"`
	ParamDefs       []engine.ParamDef      `json:"param_defs"`
	AppliedParams   map[string]float64     `json:"applied_params"`
	RawMetrics      engine.Metrics         `json:"raw_metrics"`
	NetMetrics      engine.Metrics         `json:"net_metrics"`
	GrossMetrics    engine.Metrics         `json:"gross_metrics"`
	OverlayMetrics  engine.Metrics         `json:"overlay_metrics"`
	Audits          []AuditCard            `json:"audits"`
	KillChecks      []KillCheck            `json:"kill_checks"`
	EquitySeries    []engine.EquityPoint   `json:"equity_series"`
	Waterfall       []engine.WaterfallItem `json:"waterfall"`
	Trades          []engine.Trade         `json:"trades"`
	Leakage         LeakageAudit           `json:"leakage"`
	WalkForward     WalkForwardAudit       `json:"walk_forward"`
	CostSweep       CostSweepAudit         `json:"cost_sweep"`
	Heatmap         HeatmapAudit           `json:"heatmap"`
	Stats           StatsAudit             `json:"stats"`
	Regimes         RegimesAudit           `json:"regimes"`
}
