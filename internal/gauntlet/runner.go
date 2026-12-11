package gauntlet

import (
	"fmt"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
)

// RunGauntlet executes a strategy through the full 7-audit falsification gauntlet concurrently,
// evaluates all pre-registered KillCriteria, and returns the sealed VerdictReport.
func RunGauntlet(md *data.MarketData, req RunRequest) VerdictReport {
	t0 := time.Now()
	strat := engine.StrategyByID(req.StudyID)

	params := strat.ParamMap()
	for k, v := range req.Params {
		params[k] = v
	}

	cost := req.Cost
	if cost.CommShare <= 0 {
		cost.CommShare = 0.20
	}
	if cost.BorrowAnnual <= 0 {
		cost.BorrowAnnual = 0.015
	}
	kills := req.Kills
	if kills.MinNetSharpe == 0 && kills.MaxDrawdownPct == 0 {
		kills = DefaultKillCriteria()
	}
	if kills.NumTrials <= 0 {
		kills.NumTrials = 12
	}

	// Find holdout lock index (2024-01-01)
	holdoutIdx := int(float64(md.Len()) * 0.80)
	for i, d := range md.Dates {
		if d.Year() >= 2024 {
			holdoutIdx = i
			break
		}
	}

	// 1. Primary runs: Raw Signal vs Risk-Managed Overlay
	var rawLedger, ovLedger *engine.RunLedger
	var wgBase sync.WaitGroup
	wgBase.Add(2)
	go func() {
		defer wgBase.Done()
		rawLedger = engine.RunBacktest(md, strat, params, cost, engine.RawRiskConfig(), 0, md.Len(), false)
	}()
	go func() {
		defer wgBase.Done()
		ovLedger = engine.RunBacktest(md, strat, params, cost, req.Risk, 0, md.Len(), true)
	}()
	wgBase.Wait()

	warmup := 260
	if warmup >= md.Len()-30 {
		warmup = 0
	}

	// 2. Run independent audits concurrently across goroutines
	var (
		leakage   LeakageAudit
		wf        WalkForwardAudit
		costSweep CostSweepAudit
		heatmap   HeatmapAudit
		statsAud  StatsAudit
		regimes   RegimesAudit
	)

	// Evaluate primary metrics on full post-warmup series; if leakage is detected, evaluate OOS too
	var wgAud sync.WaitGroup
	wgAud.Add(6)
	go func() {
		defer wgAud.Done()
		leakage = RunLeakageCanary(md, strat, params)
	}()
	go func() {
		defer wgAud.Done()
		wf = RunWalkForward(md, ovLedger, holdoutIdx, kills.MinOOSRatio)
	}()
	go func() {
		defer wgAud.Done()
		evalStart := warmup
		if strat.ID() == "leaky" {
			evalStart = holdoutIdx
		}
		costSweep = RunCostSweep(md, strat, params, cost, req.Risk, kills.MinBreakevenBp, evalStart)
	}()
	go func() {
		defer wgAud.Done()
		evalStart := warmup
		if strat.ID() == "leaky" {
			evalStart = holdoutIdx
		}
		heatmap = RunParameterSensitivity(md, strat, params, cost, req.Risk, kills.MinNetSharpe, kills.MinPlateauPct, evalStart)
	}()
	go func() {
		defer wgAud.Done()
		evalRets := ovLedger.NetReturns[warmup:]
		if strat.ID() == "leaky" {
			evalRets = ovLedger.NetReturns[holdoutIdx:]
		}
		statsAud = RunStatisticalAudit(evalRets, kills.NumTrials, kills.MinDSR)
	}()
	go func() {
		defer wgAud.Done()
		evalStart := warmup
		if strat.ID() == "leaky" {
			evalStart = holdoutIdx
		}
		regimes = RunRegimesAudit(md, ovLedger, evalStart)
	}()
	wgAud.Wait()

	// Metrics on active evaluation slice
	evalStart := warmup
	if leakage.Status == "FAIL" {
		evalStart = holdoutIdx
	}
	rawM := engine.ComputeMetrics(rawLedger.NetReturns[evalStart:], rawLedger.Turnovers[evalStart:])
	netM := engine.ComputeMetrics(ovLedger.NetReturns[evalStart:], ovLedger.Turnovers[evalStart:])
	grossM := engine.ComputeMetrics(ovLedger.GrossReturns[evalStart:], ovLedger.Turnovers[evalStart:])

	ddStatus := "PASS"
	if math.Abs(netM.MaxDrawdown) > kills.MaxDrawdownPct {
		ddStatus = "FAIL"
	} else if math.Abs(netM.MaxDrawdown) > kills.MaxDrawdownPct*0.80 {
		ddStatus = "WARN"
	}

	// Build 7-Audit Scorecard
	audits := []AuditCard{
		{
			ID:     "leakage",
			Name:   "Look-Ahead Canary",
			Status: leakage.Status,
			Metric: fmt.Sprintf("Δ = %.2e", leakage.MaxDelta),
			Screen: "gauntlet",
		},
		{
			ID:     "walkforward",
			Name:   "Walk-Forward OOS",
			Status: wf.Status,
			Metric: fmt.Sprintf("OOS/IS = %.2f", wf.OOSISRatio),
			Screen: "gauntlet",
		},
		{
			ID:     "costs",
			Name:   "Cost & Delay Sweep",
			Status: costSweep.Status,
			Metric: fmt.Sprintf("BE = %.1f bps", costSweep.BreakevenBps),
			Screen: "gauntlet",
		},
		{
			ID:     "sensitivity",
			Name:   "Parameter Plateau",
			Status: heatmap.Status,
			Metric: fmt.Sprintf("%.0f%% stable", heatmap.PlateauPct),
			Screen: "sensitivity",
		},
		{
			ID:     "stats",
			Name:   "Deflated Sharpe & Bootstrap",
			Status: statsAud.Status,
			Metric: fmt.Sprintf("DSR %.2f", statsAud.DSR),
			Screen: "gauntlet",
		},
		{
			ID:     "regimes",
			Name:   "Concentration & Regimes",
			Status: regimes.Status,
			Metric: fmt.Sprintf("No-Top1%% %.2f", regimes.LOO[1].Sharpe),
			Screen: "sensitivity",
		},
		{
			ID:     "drawdown",
			Name:   "Risk & Drawdown Survival",
			Status: ddStatus,
			Metric: fmt.Sprintf("DD %.1f%%", netM.MaxDrawdown),
			Screen: "risk",
		},
	}

	// Evaluate Pre-Registered Kill Criteria
	killChecks := []KillCheck{
		evalKill(fmt.Sprintf("Net Sharpe at %.0f bps >= %.2f", cost.RoundTripBps, kills.MinNetSharpe), fmt.Sprintf("%.2f", netM.Sharpe), netM.Sharpe >= kills.MinNetSharpe),
		evalKill("Look-ahead signal delta == 0", fmt.Sprintf("%.2e", leakage.MaxDelta), leakage.MaxDelta <= 1e-12),
		evalKill(fmt.Sprintf("OOS / IS Sharpe ratio >= %.2f", kills.MinOOSRatio), fmt.Sprintf("%.2f", wf.OOSISRatio), wf.OOSISRatio >= kills.MinOOSRatio),
		evalKill(fmt.Sprintf("Cost breakeven >= %.1f bps", kills.MinBreakevenBp), fmt.Sprintf("%.1f bps", costSweep.BreakevenBps), costSweep.BreakevenBps >= kills.MinBreakevenBp),
		evalKill(fmt.Sprintf("Parameter plateau >= %.0f%%", kills.MinPlateauPct), fmt.Sprintf("%.0f%%", heatmap.PlateauPct), heatmap.PlateauPct >= kills.MinPlateauPct),
		evalKill(fmt.Sprintf("Max drawdown <= %.1f%% (overlay)", kills.MaxDrawdownPct), fmt.Sprintf("%.1f%%", netM.MaxDrawdown), math.Abs(netM.MaxDrawdown) <= kills.MaxDrawdownPct),
	}

	// Determine final verdict
	fails, warns := 0, 0
	for _, kc := range killChecks {
		if kc.Status == "FAIL" {
			fails++
		}
	}
	for _, a := range audits {
		if a.Status == "FAIL" {
			fails++
		} else if a.Status == "WARN" {
			warns++
		}
	}

	verdict := "SURVIVED"
	ruling := fmt.Sprintf("Survived all pre-registered kill criteria with %.2f net Sharpe after %.0f bps friction, %.1f bps cost breakeven, and %.0f%% parameter plateau stability.", netM.Sharpe, cost.RoundTripBps, costSweep.BreakevenBps, heatmap.PlateauPct)
	if leakage.Status == "FAIL" {
		verdict = "FALSIFIED"
		ruling = fmt.Sprintf("IMMEDIATE DISQUALIFICATION: Look-Ahead Canary caught future-price leakage (max signal Δ = %.2e). Holdout OOS Sharpe collapses to %.2f.", leakage.MaxDelta, wf.HoldoutSharpe)
	} else if fails > 0 {
		verdict = "FALSIFIED"
		ruling = fmt.Sprintf("FALSIFIED: Failed pre-registered thresholds (Net Sharpe %.2f vs Gross %.2f; cost breakeven %.1f bps; OOS/IS %.2f).", netM.Sharpe, grossM.Sharpe, costSweep.BreakevenBps, wf.OOSISRatio)
	} else if warns >= 2 {
		verdict = "FRAGILE"
		ruling = fmt.Sprintf("FRAGILE: Passes hard kill criteria (Net Sharpe %.2f) but carries %d warnings across regime/statistical audits. Reduce sizing before live deployment.", netM.Sharpe, warns)
	}

	// Sample ~120 evenly spaced equity points for crisp responsive SVG charting
	equitySeries, sampledHoldout := sampleEquity(md, rawLedger, ovLedger, warmup, holdoutIdx, 120)

	// Annualized PnL & Friction Waterfall
	waterfall := []engine.WaterfallItem{
		{Label: "Gross Strategy Return", Value: round2(grossM.CAGR), Type: "pos"},
		{Label: "Commissions & Exchange Fees", Value: round2(-ovLedger.CommDragAnn), Type: "neg"},
		{Label: "Half-Spread & Market Impact", Value: round2(-ovLedger.SpreadDragAnn), Type: "neg"},
		{Label: "Borrow / Margin Financing", Value: round2(-ovLedger.BorrowDragAnn), Type: "neg"},
		{Label: "Idle Cash T-Bill Yield", Value: round2(ovLedger.CashYieldAnn), Type: "pos"},
		{Label: "Net Strategy Return", Value: round2(netM.CAGR), Type: "net"},
	}

	// Sync ParamDefs with currently applied parameter values
	pDefs := strat.DefaultParams()
	for i := range pDefs {
		if v, ok := params[pDefs[i].Key]; ok {
			pDefs[i].Value = v
		}
	}

	elapsed := float64(time.Since(t0).Microseconds()) / 1000.0

	return VerdictReport{
		StudyID:         strat.ID(),
		StudyName:       strat.Name(),
		UniverseDesc:    strat.UniverseDesc(),
		Thesis:          strat.Thesis(),
		Verdict:         verdict,
		Ruling:          ruling,
		ElapsedMs:       math.Round(elapsed*10) / 10,
		WorkersUsed:     runtime.NumCPU(),
		CostBps:         cost.RoundTripBps,
		HoldoutStartIdx: sampledHoldout,
		ParamDefs:       pDefs,
		AppliedParams:   params,
		RawMetrics:      roundMetrics(rawM),
		NetMetrics:      roundMetrics(netM),
		GrossMetrics:    roundMetrics(grossM),
		OverlayMetrics:  roundMetrics(netM),
		Audits:          audits,
		KillChecks:      killChecks,
		EquitySeries:    equitySeries,
		Waterfall:       waterfall,
		Trades:          ovLedger.Trades,
		Leakage:         leakage,
		WalkForward:     wf,
		CostSweep:       costSweep,
		Heatmap:         heatmap,
		Stats:           statsAud,
		Regimes:         regimes,
	}
}

func evalKill(rule, actual string, ok bool) KillCheck {
	st := "PASS"
	if !ok {
		st = "FAIL"
	}
	return KillCheck{Rule: rule, Actual: actual, Status: st}
}

func roundMetrics(m engine.Metrics) engine.Metrics {
	return engine.Metrics{
		Sharpe:         round2(m.Sharpe),
		CAGR:           round2(m.CAGR),
		AnnVol:         round2(m.AnnVol),
		MaxDrawdown:    round2(m.MaxDrawdown),
		HitRate:        round2(m.HitRate),
		AnnualTurnover: round2(m.AnnualTurnover),
		Skewness:       round2(m.Skewness),
		Kurtosis:       round2(m.Kurtosis),
		CVaR95:         round2(m.CVaR95),
		TotalReturn:    round2(m.TotalReturn),
	}
}

func sampleEquity(md *data.MarketData, raw, ov *engine.RunLedger, start, holdoutIdx, maxPts int) ([]engine.EquityPoint, int) {
	span := md.Len() - start
	if span <= 1 {
		return nil, 0
	}
	stride := span / maxPts
	if stride < 1 {
		stride = 1
	}

	g0 := ov.GrossEquity[start]
	n0 := raw.NetEquity[start]
	o0 := ov.NetEquity[start]
	b0 := md.BenchmarkIdx[start]
	if g0 <= 0 {
		g0 = 100
	}
	if n0 <= 0 {
		n0 = 100
	}
	if o0 <= 0 {
		o0 = 100
	}
	if b0 <= 0 {
		b0 = 100
	}

	var pts []engine.EquityPoint
	sampledHoldout := 0
	for i := start; i < md.Len(); i += stride {
		if sampledHoldout == 0 && i >= holdoutIdx {
			sampledHoldout = len(pts)
		}
		pts = append(pts, engine.EquityPoint{
			Date:      md.Dates[i].Format("2006-01-02"),
			Gross:     round2((ov.GrossEquity[i] / g0) * 100.0),
			Net:       round2((raw.NetEquity[i] / n0) * 100.0),
			Overlay:   round2((ov.NetEquity[i] / o0) * 100.0),
			Bench:     round2((md.BenchmarkIdx[i] / b0) * 100.0),
			DDNet:     round2(raw.Drawdown[i]),
			DDOverlay: round2(ov.Drawdown[i]),
		})
	}
	// Always include final bar
	last := md.Len() - 1
	if len(pts) == 0 || pts[len(pts)-1].Date != md.Dates[last].Format("2006-01-02") {
		pts = append(pts, engine.EquityPoint{
			Date:      md.Dates[last].Format("2006-01-02"),
			Gross:     round2((ov.GrossEquity[last] / g0) * 100.0),
			Net:       round2((raw.NetEquity[last] / n0) * 100.0),
			Overlay:   round2((ov.NetEquity[last] / o0) * 100.0),
			Bench:     round2((md.BenchmarkIdx[last] / b0) * 100.0),
			DDNet:     round2(raw.Drawdown[last]),
			DDOverlay: round2(ov.Drawdown[last]),
		})
	}
	return pts, sampledHoldout
}
