package report

import (
	"os"
	"strings"
	"testing"

	"github.com/mohabgabber/falsify/internal/data"
	"github.com/mohabgabber/falsify/internal/engine"
	"github.com/mohabgabber/falsify/internal/gauntlet"
)

func TestExportDossierWritesHTMLAndJSON(t *testing.T) {
	md := data.GenerateSyntheticVault(0xF4151F7)
	rep := gauntlet.RunGauntlet(md, gauntlet.RunRequest{
		StudyID: "momentum",
		Cost:    engine.CostConfig{RoundTripBps: 15, CommShare: 0.2, BorrowAnnual: 0.015},
		Risk:    engine.DefaultRiskConfig(),
		Kills:   gauntlet.DefaultKillCriteria(),
	})
	dir := t.TempDir()
	htmlPath, jsonPath, err := ExportDossier(dir, rep)
	if err != nil {
		t.Fatalf("ExportDossier failed: %v", err)
	}
	rawHTML, err := os.ReadFile(htmlPath)
	if err != nil || !strings.Contains(string(rawHTML), rep.StudyName) {
		t.Fatalf("unexpected HTML dossier: %v", err)
	}
	rawJSON, err := os.ReadFile(jsonPath)
	if err != nil || !strings.Contains(string(rawJSON), rep.Verdict) {
		t.Fatalf("unexpected JSON summary: %v", err)
	}
}
