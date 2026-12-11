package gauntlet

import (
	"testing"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
)

func TestLeakageCanaryCatchesLeakyStrategyAndPassesCausal(t *testing.T) {
	md := data.GenerateSyntheticVault(0xF4151F7)

	mom := &engine.VolManagedMomentum{}
	momAudit := RunLeakageCanary(md, mom, mom.ParamMap())
	if momAudit.Status != "PASS" || momAudit.MaxDelta > 1e-12 {
		t.Fatalf("causal momentum failed canary: %+v", momAudit)
	}

	leaky := &engine.LeakyAdaptiveRSI{}
	leakyAudit := RunLeakageCanary(md, leaky, leaky.ParamMap())
	if leakyAudit.Status != "FAIL" || leakyAudit.MaxDelta <= 1e-6 {
		t.Fatalf("expected canary to catch leaky strategy, got %+v", leakyAudit)
	}
}

func TestFullGauntletRunsAllThreeStudiesCleanly(t *testing.T) {
	md := data.GenerateSyntheticVault(0xF4151F7)
	for _, id := range []string{"momentum", "reversion", "leaky"} {
		rep := RunGauntlet(md, RunRequest{
			StudyID: id,
			Cost:    engine.CostConfig{RoundTripBps: 15, CommShare: 0.2, BorrowAnnual: 0.015},
			Risk:    engine.DefaultRiskConfig(),
			Kills:   DefaultKillCriteria(),
		})
		if len(rep.Audits) != 7 {
			t.Fatalf("%s: expected 7 audits, got %d", id, len(rep.Audits))
		}
		if len(rep.EquitySeries) < 50 {
			t.Fatalf("%s: expected sampled equity series, got %d", id, len(rep.EquitySeries))
		}
		if id == "leaky" && rep.Verdict != "FALSIFIED" {
			t.Fatalf("expected leaky strategy to be FALSIFIED, got %s", rep.Verdict)
		}
		if id == "reversion" && rep.Verdict != "FALSIFIED" {
			t.Fatalf("expected high-turnover reversion at 15 bps to be FALSIFIED, got %s", rep.Verdict)
		}
		t.Logf("%-10s => %-9s | NetSharpe=%.2f GrossSharpe=%.2f BE=%.1fbps Plateau=%.0f%% OOS/IS=%.2f DSR=%.2f (%.1f ms)",
			id, rep.Verdict, rep.NetMetrics.Sharpe, rep.GrossMetrics.Sharpe,
			rep.CostSweep.BreakevenBps, rep.Heatmap.PlateauPct, rep.WalkForward.OOSISRatio, rep.Stats.DSR, rep.ElapsedMs)
	}
}
