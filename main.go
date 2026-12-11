package main

import (
	"embed"
	"flag"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/mohabgabber/falsify/internal/engine"
	"github.com/mohabgabber/falsify/internal/gauntlet"
	"github.com/mohabgabber/falsify/internal/report"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	cliMode := flag.Bool("cli", false, "Run headless CLI audit instead of launching the desktop UI")
	studyID := flag.String("study", "momentum", "Study ID to run in CLI mode (momentum, reversion, leaky)")
	costBps := flag.Float64("bps", 15.0, "Round-trip trading friction in basis points")
	exportDir := flag.String("export", "", "Optional directory to write HTML + JSON research dossier")
	flag.Parse()

	app := NewApp()

	if *cliMode {
		kills := gauntlet.DefaultKillCriteria()
		if *studyID == "reversion" {
			kills.NumTrials = 28
		} else if *studyID == "leaky" {
			kills.NumTrials = 140
		}
		rep := app.RunStudy(gauntlet.RunRequest{
			StudyID: *studyID,
			Cost: engine.CostConfig{
				RoundTripBps: *costBps,
				CommShare:    0.20,
				BorrowAnnual: 0.015,
			},
			Risk:  engine.DefaultRiskConfig(),
			Kills: kills,
		})
		fmt.Printf("FALSIFY VERDICT: %s | %s (%.1f ms, %d workers)\n", rep.Verdict, rep.StudyName, rep.ElapsedMs, rep.WorkersUsed)
		fmt.Printf("Ruling: %s\n", rep.Ruling)
		fmt.Printf("Net Sharpe: %.2f | Gross Sharpe: %.2f | Net CAGR: %.1f%% | Max DD: %.1f%% | Cost Breakeven: %.1f bps | DSR: %.2f\n",
			rep.NetMetrics.Sharpe, rep.GrossMetrics.Sharpe, rep.NetMetrics.CAGR, rep.NetMetrics.MaxDrawdown, rep.CostSweep.BreakevenBps, rep.Stats.DSR)
		for _, a := range rep.Audits {
			fmt.Printf("  [%-4s] %-28s %s\n", a.Status, a.Name, a.Metric)
		}
		if *exportDir != "" {
			htmlPath, jsonPath, err := report.ExportDossier(*exportDir, rep)
			if err != nil {
				fmt.Fprintf(os.Stderr, "export error: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("Exported dossier:\n  HTML: %s\n  JSON: %s\n", htmlPath, jsonPath)
		}
		return
	}

	err := wails.Run(&options.App{
		Title:            "Falsify — Quant Strategy Falsification Workbench",
		Width:            1360,
		Height:           860,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 13, G: 17, B: 23, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
			Theme:                windows.SystemDefault,
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "falsify error: %v\n", err)
		os.Exit(1)
	}
}
