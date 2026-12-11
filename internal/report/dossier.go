package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"time"

	"github.com/mohabgabber/falsify/internal/gauntlet"
)

const dossierHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Falsify Dossier — {{.StudyName}} ({{.Verdict}})</title>
<style>
  :root { --bg:#0d1117; --card:#161b22; --ink:#e6edf3; --muted:#8b949e; --line:#30363d; --pass:#3fb950; --warn:#d29922; --fail:#f85149; --accent:#58a6ff; }
  * { box-sizing:border-box; }
  body { margin:0; padding:32px 20px; background:var(--bg); color:var(--ink); font:14px/1.6 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif; }
  .wrap { max-width:960px; margin:0 auto; }
  .card { background:var(--card); border:1px solid var(--line); border-radius:12px; padding:20px 24px; margin-bottom:18px; }
  h1 { margin:0 0 8px; font-size:24px; }
  h2 { margin:0 0 12px; font-size:16px; }
  .badge { display:inline-block; padding:3px 10px; border-radius:6px; font-weight:700; font-size:12px; letter-spacing:.05em; }
  .SURVIVED,.PASS { background:#1c3d26; color:var(--pass); }
  .FRAGILE,.WARN { background:#3d2f14; color:var(--warn); }
  .FALSIFIED,.FAIL { background:#3d1b1d; color:var(--fail); }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(160px,1fr)); gap:12px; }
  .kpi { background:var(--bg); border:1px solid var(--line); border-radius:8px; padding:12px; }
  .kpi .lbl { font-size:12px; color:var(--muted); }
  .kpi .val { font:700 20px/1.3 ui-monospace,Consolas,monospace; margin-top:4px; }
  table { width:100%; border-collapse:collapse; font-size:13px; }
  th,td { text-align:left; padding:8px 10px; border-bottom:1px solid var(--line); }
  th { color:var(--muted); font-weight:600; }
  .num { text-align:right; font-family:ui-monospace,Consolas,monospace; }
  .muted { color:var(--muted); }
</style>
</head>
<body>
<div class="wrap">
  <div class="card">
    <span class="badge {{.Verdict}}">{{.Verdict}}</span>
    <h1>{{.StudyName}}</h1>
    <p class="muted">{{.UniverseDesc}} · Generated {{.GeneratedAt}} · Computed in {{printf "%.1f" .ElapsedMs}} ms ({{.WorkersUsed}} Go workers)</p>
    <p>{{.Ruling}}</p>
  </div>
  <div class="card">
    <h2>Key Performance &amp; Risk Metrics (Net @ {{printf "%.0f" .CostBps}} bps)</h2>
    <div class="grid">
      <div class="kpi"><div class="lbl">Net Sharpe</div><div class="val">{{printf "%.2f" .NetMetrics.Sharpe}}</div></div>
      <div class="kpi"><div class="lbl">Gross Sharpe</div><div class="val">{{printf "%.2f" .GrossMetrics.Sharpe}}</div></div>
      <div class="kpi"><div class="lbl">Net CAGR</div><div class="val">{{printf "%.1f" .NetMetrics.CAGR}}%</div></div>
      <div class="kpi"><div class="lbl">Max Drawdown</div><div class="val">{{printf "%.1f" .NetMetrics.MaxDrawdown}}%</div></div>
      <div class="kpi"><div class="lbl">Cost Breakeven</div><div class="val">{{printf "%.1f" .CostSweep.BreakevenBps}} bps</div></div>
      <div class="kpi"><div class="lbl">Deflated Sharpe</div><div class="val">{{printf "%.2f" .Stats.DSR}}</div></div>
    </div>
  </div>
  <div class="card">
    <h2>7-Audit Falsification Scorecard</h2>
    <table>
      <thead><tr><th>Audit</th><th>Metric</th><th class="num">Result</th></tr></thead>
      <tbody>
      {{range .Audits}}<tr><td>{{.Name}}</td><td class="muted">{{.Metric}}</td><td class="num"><span class="badge {{.Status}}">{{.Status}}</span></td></tr>{{end}}
      </tbody>
    </table>
  </div>
  <div class="card">
    <h2>Pre-Registered Kill Criteria</h2>
    <table>
      <thead><tr><th>Rule</th><th class="num">Actual</th><th class="num">Status</th></tr></thead>
      <tbody>
      {{range .KillChecks}}<tr><td>{{.Rule}}</td><td class="num">{{.Actual}}</td><td class="num"><span class="badge {{.Status}}">{{.Status}}</span></td></tr>{{end}}
      </tbody>
    </table>
  </div>
  <div class="card">
    <h2>Regime Breakdown</h2>
    <table>
      <thead><tr><th>Regime</th><th>Period</th><th class="num">Return</th><th class="num">Sharpe</th><th class="num">Max DD</th><th class="num">Hit Rate</th></tr></thead>
      <tbody>
      {{range .Regimes.Regimes}}<tr><td>{{.Name}}</td><td class="muted">{{.Period}}</td><td class="num">{{printf "%.1f" .NetRet}}%</td><td class="num">{{printf "%.2f" .Sharpe}}</td><td class="num">{{printf "%.1f" .MaxDD}}%</td><td class="num">{{printf "%.1f" .HitRate}}%</td></tr>{{end}}
      </tbody>
    </table>
  </div>
</div>
</body>
</html>
`

// ExportDossier writes both a self-contained HTML dossier and a structured summary.json into outDir.
func ExportDossier(outDir string, rep gauntlet.VerdictReport) (string, string, error) {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return "", "", err
	}
	tmpl, err := template.New("dossier").Parse(dossierHTML)
	if err != nil {
		return "", "", err
	}
	payload := struct {
		gauntlet.VerdictReport
		GeneratedAt string
	}{
		VerdictReport: rep,
		GeneratedAt:   time.Now().UTC().Format("2006-01-02 15:04 UTC"),
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, payload); err != nil {
		return "", "", err
	}
	htmlPath := filepath.Join(outDir, fmt.Sprintf("%s-dossier.html", rep.StudyID))
	jsonPath := filepath.Join(outDir, fmt.Sprintf("%s-summary.json", rep.StudyID))
	if err := os.WriteFile(htmlPath, buf.Bytes(), 0644); err != nil {
		return "", "", err
	}
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(jsonPath, raw, 0644); err != nil {
		return "", "", err
	}
	return htmlPath, jsonPath, nil
}
