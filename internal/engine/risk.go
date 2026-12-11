package engine

import "math"

// DefaultRiskConfig returns disciplined default portfolio risk overlay settings.
func DefaultRiskConfig() RiskConfig {
	return RiskConfig{
		VolTargetEnabled: true,
		TargetVolAnnual:  0.10,
		DDBreakerEnabled: true,
		DDTrigger:        -0.10,
		TurnoverBufOn:    true,
		TurnoverBuffer:   0.02,
		MaxGross:         1.25,
	}
}

// RawRiskConfig disables overlays to measure unhedged raw signal behavior.
func RawRiskConfig() RiskConfig {
	return RiskConfig{
		VolTargetEnabled: false,
		DDBreakerEnabled: false,
		TurnoverBufOn:    false,
		MaxGross:         1.50,
	}
}

// ApplyRiskOverlay transforms raw target weights using strictly lagging realized
// portfolio volatility, current drawdown, gross caps, and a no-trade turnover buffer.
func ApplyRiskOverlay(
	raw map[string]float64,
	prev map[string]float64,
	recentNetRets []float64,
	currentDD float64,
	cfg RiskConfig,
) map[string]float64 {
	out := make(map[string]float64, len(raw))
	scale := 1.0

	// 1. Volatility targeting using strictly lagging 20-day realized portfolio vol
	if cfg.VolTargetEnabled && cfg.TargetVolAnnual > 0 && len(recentNetRets) >= 20 {
		window := recentNetRets[len(recentNetRets)-20:]
		m := mean(window)
		var ss float64
		for _, r := range window {
			d := r - m
			ss += d * d
		}
		annVol := math.Sqrt(ss/float64(len(window)-1)) * math.Sqrt(252.0)
		if annVol > 0.03 {
			volScale := cfg.TargetVolAnnual / annVol
			if volScale > 1.25 {
				volScale = 1.25
			}
			if volScale < 0.25 {
				volScale = 0.25
			}
			scale *= volScale
		}
	}

	// 2. Drawdown circuit breaker (cut exposure 50% past trigger, 75% past 1.5x trigger)
	if cfg.DDBreakerEnabled && cfg.DDTrigger < 0 {
		if currentDD <= cfg.DDTrigger*1.5 {
			scale *= 0.25
		} else if currentDD <= cfg.DDTrigger {
			scale *= 0.50
		}
	}

	gross := 0.0
	for sym, w := range raw {
		scaled := w * scale
		out[sym] = scaled
		gross += math.Abs(scaled)
	}

	// 3. Gross exposure cap
	if cfg.MaxGross > 0 && gross > cfg.MaxGross {
		capScale := cfg.MaxGross / gross
		for sym := range out {
			out[sym] *= capScale
		}
	}

	// 4. No-trade turnover buffer to suppress fee-bleeding micro-rebalances
	if cfg.TurnoverBufOn && cfg.TurnoverBuffer > 0 && prev != nil {
		// Check union of symbols in prev and out
		allSyms := make(map[string]struct{}, len(prev)+len(out))
		for s := range prev {
			allSyms[s] = struct{}{}
		}
		for s := range out {
			allSyms[s] = struct{}{}
		}
		for s := range allSyms {
			pw := prev[s]
			tw := out[s]
			if math.Abs(tw-pw) < cfg.TurnoverBuffer {
				if pw == 0 {
					delete(out, s)
				} else {
					out[s] = pw
				}
			}
		}
	}

	return out
}
