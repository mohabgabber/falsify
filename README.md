# Falsify

**A local-first Go desktop workbench for falsifying systematic trading strategies before risking capital.**

Most backtesters optimize for an attractive equity curve. **Falsify** treats every trading idea as guilty until it survives a concurrent 7-audit falsification gauntlet—testing for hidden look-ahead bias, realistic transaction costs and execution lag, out-of-sample decay, parameter cliffs, statistical multiple-testing luck, concentration risk, and drawdown survival.

Compiles into a single standalone Windows desktop executable (`falsify.exe`) powered by a pure-Go quantitative engine and native WebView2 UI—**100% offline, zero Python runtime, zero external API keys required**.

---

## Download & Run (Windows `.exe`)

Download the latest prebuilt **`falsify-windows-amd64.exe`** directly from [GitHub Releases](https://github.com/mohabgabber/falsify/releases) (automatically built and signed with `SHA256SUMS.txt` on every tagged release).

Double-click `falsify-windows-amd64.exe` to launch the desktop workbench.

---

## What It Tests (The 7-Audit Gauntlet)

Every run evaluates a strategy against pre-registered **Kill Criteria** and seals a **`SURVIVED`**, **`FRAGILE`**, or **`FALSIFIED`** verdict:

1. **Look-Ahead Canary (`internal/gauntlet/leakage.go`)** — Clones the dataset, injects severe price shocks (`+1000%` / `-90%`) strictly after random cutoff dates $t_k$, re-runs signal generation, and fails immediately if any weight at $t \le t_k$ shifts by more than `1e-12`.
2. **Walk-Forward & Locked Holdout (`walkforward.go`)** — Evaluates rolling in-sample → out-of-sample splits plus an untouched 2024–2026 holdout to measure IS-to-OOS Sharpe decay.
3. **Cost & Execution Delay Breakeven (`costs.go`)** — Concurrently sweeps round-trip friction (`0–50 bps`) and fill delay (`+0 / +1 / +2` extra bars) to solve for exact breakeven cost (bps) and signal half-life.
4. **2D Parameter Plateau Heatmap (`sensitivity.go`)** — Runs a concurrent 6×6 parameter neighborhood sweep across Go goroutines and scores plateau stability (% of nearby cells passing the kill floor).
5. **Statistical Reality Check (`stats.go`)** — Computes the **Deflated Sharpe Ratio (DSR)** adjusting for skewness, kurtosis, sample length, and number of trials tested, alongside a **Stationary Block Bootstrap** 95% confidence interval and a placebo timing test.
6. **Concentration & Macro Regimes (`regimes.go`)** — Runs Leave-One-Out stress tests (drop best 1% trading days, drop best asset, drop best calendar year) and slices performance across Low-Vol Expansion, 2020 COVID Shock, 2022 Rate-Hike Bear, and Locked Holdout.
7. **Risk Overlay & Friction Attribution (`internal/engine/risk.go`)** — Compares raw signals against lagging 10% volatility targeting, a `-10%` drawdown circuit breaker, and a `2%` no-trade turnover buffer, with full annualized PnL attribution (gross return, commissions, spread/impact, borrow cost, and idle cash yield).

---

## Bundled Empirical Studies

Falsify ships with three built-in Go strategies over a deterministic 15-year multi-asset vault (plus native CSV import for your own OHLCV data):

| Study | Strategy | Expected Behavior |
| --- | --- | --- |
| **01 · `momentum`** | Volatility-managed cross-sectional ETF momentum (weekly rebalance) | **SURVIVED** — Passes canary (`Δ = 0`), broad parameter plateau, strong OOS/IS stability, survives 15 bps costs. |
| **02 · `reversion`** | Short-horizon daily RSI(2) mean reversion (daily rebalance) | **FALSIFIED** — High gross Sharpe (`>1.3`) that collapses under realistic 15 bps turnover friction and execution lag. |
| **03 · `leaky`** | Deliberately contaminated adaptive RSI signal | **FALSIFIED** — Caught red-handed by the Look-Ahead Canary (`Δ > 0`) and holdout OOS collapse. |

---

## Desktop Screens

- **Verdict Overview:** Verdict hero banner, KPI cards, interactive Gross/Net/Overlay/Benchmark equity & underwater drawdown SVG charts, and clickable 7-audit scorecard.
- **Hypothesis & Rules:** Economic rationale, live Go parameter sliders, and editable pre-registered kill criteria.
- **7-Audit Gauntlet:** Interactive round-trip cost slider (`0–50 bps`), execution lag toggles (`+0/+1/+2` bars), walk-forward bar chart, Look-Ahead Canary probe table, and Deflated Sharpe / bootstrap panel.
- **Sensitivity & Regimes:** Interactive 6×6 parameter plateau heatmap, leave-one-out concentration bars, and macro regime matrix.
- **Risk & Trade Ledger:** Live toggleable risk overlays (vol target, drawdown breaker, turnover buffer), friction waterfall, and searchable next-bar fill ledger.
- **Local Data Vault:** Point-in-time instrument table, native Windows OHLCV CSV importer, data hygiene checker, and deterministic synthetic regime generator.

---

## Architecture

```text
falsify/
├── main.go                       # Wails v2 desktop entry point + headless --cli mode
├── app.go                        # Go methods bound to the desktop frontend
├── frontend/dist/                # 100% offline HTML/CSS/JS desktop UI (dark & light themes)
├── internal/
│   ├── data/                     # Causal MarketView slicer, synthetic regime vault, CSV importer
│   ├── engine/                   # Causal t -> t+1 backtester, risk overlay, friction accounting, strategies
│   ├── gauntlet/                 # Concurrent 7-audit falsification runner & verdict engine
│   └── report/                   # Self-contained HTML research dossier + JSON summary exporter
└── .github/workflows/
    ├── ci.yml                    # Go vet, unit tests (Linux + Windows), Windows .exe build check
    └── release.yml               # Automatic Windows .exe + SHA256SUMS.txt GitHub Release on v* tags
```

---

## Build From Source

Requires **Go 1.27+** (and Microsoft Edge WebView2 on Windows, pre-installed on Windows 10/11).

```powershell
git clone https://github.com/mohabgabber/falsify.git
cd falsify

# Run all unit and gauntlet tests
go test -v ./...

# Build standalone Windows desktop executable
go build -tags "desktop,production" -trimpath -ldflags "-H=windowsgui -s -w" -o build/bin/falsify.exe .

# Launch desktop app
.\build\bin\falsify.exe
```

### Headless CLI Mode

You can also run any study and export a standalone HTML/JSON dossier from the terminal:

```powershell
go run . --cli --study momentum --bps 15 --export ./reports
go run . --cli --study reversion --bps 15
go run . --cli --study leaky
```

### Cutting a New Release

Push a version tag to trigger GitHub Actions to run tests, compile `falsify-windows-amd64.exe`, compute `SHA256SUMS.txt`, and publish the GitHub Release automatically:

```sh
git tag v0.1.0
git push origin v0.1.0
```

---

## License

Original project material is licensed under the [GNU General Public License, version 3 only](LICENSE) (GPL-3.0-only). See [COPYRIGHT.md](COPYRIGHT.md).
