package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
	"github.com/mohabgabber/falsify/internal/gauntlet"
	"github.com/mohabgabber/falsify/internal/report"
)

// StudySummary describes a selectable empirical study for the desktop UI.
type StudySummary struct {
	ID           string                `json:"id"`
	Name         string                `json:"name"`
	UniverseDesc string                `json:"universe_desc"`
	Thesis       string                `json:"thesis"`
	Params       []engine.ParamDef     `json:"params"`
	DefaultCost  engine.CostConfig     `json:"default_cost"`
	DefaultRisk  engine.RiskConfig     `json:"default_risk"`
	DefaultKills gauntlet.KillCriteria `json:"default_kills"`
}

// VaultSummary describes the active local market data vault.
type VaultSummary struct {
	Seed        int64                 `json:"seed"`
	TotalBars   int                   `json:"total_bars"`
	Instruments []data.InstrumentMeta `json:"instruments"`
	Issues      []string              `json:"issues"`
}

// App exposes Go quant engine methods to the Wails desktop frontend.
type App struct {
	ctx        context.Context
	mu         sync.RWMutex
	seed       int64
	marketData *data.MarketData
	lastReport map[string]gauntlet.VerdictReport
}

// NewApp initializes the desktop application with a deterministic local synthetic vault.
func NewApp() *App {
	const defaultSeed = int64(0xF4151F7)
	return &App{
		seed:       defaultSeed,
		marketData: data.GenerateSyntheticVault(defaultSeed),
		lastReport: make(map[string]gauntlet.VerdictReport),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// ListStudies returns all built-in strategies and their default configurations.
func (a *App) ListStudies() []StudySummary {
	strats := engine.Registry()
	out := make([]StudySummary, 0, len(strats))
	for _, s := range strats {
		kills := gauntlet.DefaultKillCriteria()
		if s.ID() == "reversion" {
			kills.NumTrials = 28
		} else if s.ID() == "leaky" {
			kills.NumTrials = 140
		}
		out = append(out, StudySummary{
			ID:           s.ID(),
			Name:         s.Name(),
			UniverseDesc: s.UniverseDesc(),
			Thesis:       s.Thesis(),
			Params:       s.DefaultParams(),
			DefaultCost: engine.CostConfig{
				RoundTripBps: 15.0,
				CommShare:    0.20,
				BorrowAnnual: 0.015,
				ExtraLagBars: 0,
			},
			DefaultRisk:  engine.DefaultRiskConfig(),
			DefaultKills: kills,
		})
	}
	return out
}

// RunStudy runs the complete 7-audit falsification gauntlet in parallel Go goroutines.
func (a *App) RunStudy(req gauntlet.RunRequest) gauntlet.VerdictReport {
	a.mu.RLock()
	md := a.marketData
	a.mu.RUnlock()

	if req.StudyID == "" {
		req.StudyID = "momentum"
	}
	rep := gauntlet.RunGauntlet(md, req)

	a.mu.Lock()
	a.lastReport[rep.StudyID] = rep
	a.mu.Unlock()
	return rep
}

// ExportDossier writes the latest HTML + JSON research dossier for studyID to a chosen folder.
func (a *App) ExportDossier(studyID string) (string, error) {
	a.mu.RLock()
	rep, ok := a.lastReport[studyID]
	a.mu.RUnlock()
	if !ok {
		rep = a.RunStudy(gauntlet.RunRequest{
			StudyID: studyID,
			Cost:    engine.CostConfig{RoundTripBps: 15.0, CommShare: 0.20, BorrowAnnual: 0.015},
			Risk:    engine.DefaultRiskConfig(),
			Kills:   gauntlet.DefaultKillCriteria(),
		})
	}

	outDir := "reports"
	if a.ctx != nil {
		chosen, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
			Title: "Choose folder to export Falsify Research Dossier",
		})
		if err == nil && chosen != "" {
			outDir = chosen
		}
	}

	htmlPath, _, err := report.ExportDossier(outDir, rep)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(htmlPath)
	if err != nil {
		return htmlPath, nil
	}
	return absPath, nil
}

// ListVault returns metadata and hygiene diagnostics for all cached market instruments.
func (a *App) ListVault() VaultSummary {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return VaultSummary{
		Seed:        a.seed,
		TotalBars:   a.marketData.Len(),
		Instruments: a.marketData.Meta,
		Issues:      data.Validate(a.marketData),
	}
}

// ImportCSVDialog opens a native Windows file picker to import an OHLCV CSV into the local vault.
func (a *App) ImportCSVDialog() (VaultSummary, error) {
	if a.ctx == nil {
		return a.ListVault(), fmt.Errorf("file dialog requires desktop GUI runtime")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import OHLCV CSV (Date,Open,High,Low,Close,Volume)",
		Filters: []runtime.FileFilter{
			{DisplayName: "CSV Market Data (*.csv)", Pattern: "*.csv"},
		},
	})
	if err != nil {
		return a.ListVault(), err
	}
	if path == "" {
		return a.ListVault(), nil
	}
	sym, bars, err := data.LoadCSVSeries(path)
	if err != nil {
		return a.ListVault(), err
	}
	a.mu.Lock()
	err = a.marketData.MergeSymbol(sym, "Imported CSV", bars)
	a.mu.Unlock()
	return a.ListVault(), err
}

// RegenerateSynthetic rebuilds the local multi-asset vault with a new deterministic seed.
func (a *App) RegenerateSynthetic(seed int64) VaultSummary {
	if seed == 0 {
		seed = 0xF4151F7
	}
	a.mu.Lock()
	a.seed = seed
	a.marketData = data.GenerateSyntheticVault(seed)
	a.mu.Unlock()
	return a.ListVault()
}

// RunDataHygiene checks date monotonicity, missing values, and price validity.
func (a *App) RunDataHygiene() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return data.Validate(a.marketData)
}
