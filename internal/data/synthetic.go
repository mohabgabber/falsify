package data

import (
	"math"
	"math/rand"
	"time"
)

type synthProfile struct {
	Symbol     string
	AssetClass string
	BaseDrift  float64 // annualized drift
	BaseVol    float64 // annualized vol
	BetaEq     float64 // equity market factor loading
	BetaRate   float64 // rate-hike factor loading
	TrendSens  float64 // cross-sectional persistent leadership strength
	RevStrength float64 // short-horizon daily mean-reversion strength
	StartPx    float64
}

var defaultProfiles = []synthProfile{
	{Symbol: "SPY", AssetClass: "US Large Cap", BaseDrift: 0.085, BaseVol: 0.145, BetaEq: 1.00, BetaRate: -0.15, TrendSens: 0.85, RevStrength: 0.07, StartPx: 127.5},
	{Symbol: "QQQ", AssetClass: "US Nasdaq 100", BaseDrift: 0.115, BaseVol: 0.195, BetaEq: 1.18, BetaRate: -0.35, TrendSens: 1.10, RevStrength: 0.08, StartPx: 56.8},
	{Symbol: "IWM", AssetClass: "US Small Cap", BaseDrift: 0.070, BaseVol: 0.205, BetaEq: 1.15, BetaRate: -0.20, TrendSens: 0.90, RevStrength: 0.08, StartPx: 74.2},
	{Symbol: "EFA", AssetClass: "Intl Developed", BaseDrift: 0.055, BaseVol: 0.160, BetaEq: 0.85, BetaRate: -0.10, TrendSens: 0.80, RevStrength: 0.06, StartPx: 50.1},
	{Symbol: "EEM", AssetClass: "Emerging Mkts", BaseDrift: 0.050, BaseVol: 0.215, BetaEq: 0.90, BetaRate: -0.18, TrendSens: 0.95, RevStrength: 0.07, StartPx: 38.4},
	{Symbol: "TLT", AssetClass: "US 20Y+ Treas", BaseDrift: 0.032, BaseVol: 0.145, BetaEq: -0.30, BetaRate: -0.90, TrendSens: 1.05, RevStrength: 0.05, StartPx: 118.0},
	{Symbol: "IEF", AssetClass: "US 7-10Y Treas", BaseDrift: 0.025, BaseVol: 0.072, BetaEq: -0.18, BetaRate: -0.45, TrendSens: 0.70, RevStrength: 0.04, StartPx: 105.0},
	{Symbol: "GLD", AssetClass: "Gold Spot ETF", BaseDrift: 0.068, BaseVol: 0.150, BetaEq: 0.05, BetaRate: 0.20, TrendSens: 1.00, RevStrength: 0.05, StartPx: 155.0},
	{Symbol: "XLE", AssetClass: "Energy Sector", BaseDrift: 0.062, BaseVol: 0.240, BetaEq: 0.80, BetaRate: 0.55, TrendSens: 1.15, RevStrength: 0.07, StartPx: 69.5},
	{Symbol: "XLF", AssetClass: "Financials ETF", BaseDrift: 0.078, BaseVol: 0.195, BetaEq: 1.05, BetaRate: 0.25, TrendSens: 0.90, RevStrength: 0.07, StartPx: 13.4},
}

// GenerateSyntheticVault creates a deterministic 15-year (2012-2026) multi-asset daily OHLCV
// dataset with realistic macro regimes (expansion, 2020 COVID shock, 2022 inflation/rate hike,
// and 2024-2026 OOS holdout) plus persistent sector rotation and short-term bounce microstructure.
func GenerateSyntheticVault(seed int64) *MarketData {
	rng := rand.New(rand.NewSource(seed))
	start := time.Date(2012, 1, 3, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	var dates []time.Time
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			continue
		}
		dates = append(dates, d)
	}
	T := len(dates)
	N := len(defaultProfiles)

	symbols := make([]string, N)
	bars := make(map[string][]Bar, N)
	prices := make([]float64, N)
	prevRet := make([]float64, N)
	regimeAlpha := make([]float64, N) // slow persistent cross-sectional drift (rotates every ~9 months)

	for i, p := range defaultProfiles {
		symbols[i] = p.Symbol
		bars[p.Symbol] = make([]Bar, T)
		prices[i] = p.StartPx
		regimeAlpha[i] = rng.NormFloat64() * 0.09
	}

	cashRate := make([]float64, T)
	bench := make([]float64, T)

	for t := 0; t < T; t++ {
		dt := dates[t]
		y, m := dt.Year(), dt.Month()

		// Macro regime controls
		volMult := 1.0
		eqShock := 0.0
		rateShock := 0.0
		rf := 0.015

		switch {
		case y == 2020 && (m == time.February || m == time.March):
			volMult = 2.6
			eqShock = -0.0055
			rateShock = -0.004
			rf = 0.003
		case y == 2020 && (m >= time.April && m <= time.August):
			volMult = 1.45
			eqShock = 0.0035
			rf = 0.002
		case y == 2022:
			volMult = 1.55
			eqShock = -0.0009
			rateShock = 0.0026
			rf = 0.032
		case y >= 2023 && y <= 2026:
			volMult = 1.05
			rf = 0.044
		case y >= 2018 && y <= 2019:
			rf = 0.022
		default:
			rf = 0.005
		}
		cashRate[t] = rf

		// Slowly rotate persistent leadership (creates realistic ~12-month cross-sectional momentum)
		if t%220 == 0 && t > 0 {
			for i := 0; i < N; i++ {
				regimeAlpha[i] = 0.45*regimeAlpha[i] + rng.NormFloat64()*0.14
			}
		}

		mktFactor := eqShock + rng.NormFloat64()*(0.0082*volMult)
		rateFactor := rateShock + rng.NormFloat64()*(0.0045*volMult)

		for i, p := range defaultProfiles {
			dailyDrift := (p.BaseDrift + p.TrendSens*regimeAlpha[i]) / 252.0
			idioVol := (p.BaseVol * volMult) / math.Sqrt(252.0)
			// Short-horizon daily bounce microstructure (strong gross, fragile to costs/lag)
			reversion := -p.RevStrength * prevRet[i]
			noise := rng.NormFloat64() * idioVol
			ret := dailyDrift + p.BetaEq*mktFactor + p.BetaRate*rateFactor + reversion + noise
			if ret < -0.14 {
				ret = -0.14
			} else if ret > 0.14 {
				ret = 0.14
			}

			openPx := prices[i] * (1.0 + 0.18*ret + rng.NormFloat64()*0.0012)
			closePx := prices[i] * (1.0 + ret)
			if closePx < 1.0 {
				closePx = 1.0
			}
			if openPx < 1.0 {
				openPx = 1.0
			}
			hi := math.Max(openPx, closePx) * (1.0 + math.Abs(rng.NormFloat64())*0.004*volMult)
			lo := math.Min(openPx, closePx) * (1.0 - math.Abs(rng.NormFloat64())*0.004*volMult)
			vol := (12e6 + rng.Float64()*28e6) * volMult

			bars[p.Symbol][t] = Bar{
				Date:   dt,
				Open:   round2(openPx),
				High:   round2(hi),
				Low:    round2(lo),
				Close:  round2(closePx),
				Volume: math.Round(vol),
			}
			prevRet[i] = (closePx - prices[i]) / prices[i]
			prices[i] = closePx
		}

		// 60/40 SPY / IEF benchmark normalized to 100
		if t == 0 {
			bench[t] = 100.0
		} else {
			rSPY := bars["SPY"][t].Close/bars["SPY"][t-1].Close - 1.0
			rIEF := bars["IEF"][t].Close/bars["IEF"][t-1].Close - 1.0
			bench[t] = bench[t-1] * (1.0 + 0.6*rSPY + 0.4*rIEF)
		}
	}

	meta := make([]InstrumentMeta, N)
	for i, p := range defaultProfiles {
		meta[i] = InstrumentMeta{
			Symbol:      p.Symbol,
			AssetClass:  p.AssetClass,
			StartDate:   dates[0].Format("2006-01-02"),
			EndDate:     dates[T-1].Format("2006-01-02"),
			Bars:        T,
			CorpActions: "Split + Div Adjusted",
			Health:      "OK",
			Source:      "Synthetic Regime Vault",
		}
	}

	return &MarketData{
		Dates:        dates,
		Symbols:      symbols,
		Meta:         meta,
		Bars:         bars,
		CashRate:     cashRate,
		BenchmarkIdx: bench,
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
