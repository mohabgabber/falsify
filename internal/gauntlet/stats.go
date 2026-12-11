package gauntlet

import (
	"math"
	"math/rand"
	"sort"

	"github.com/mohabgabber/falsify/internal/engine"
)

// RunStatisticalAudit computes:
//  1. Deflated Sharpe Ratio (Bailey & Lopez de Prado) adjusting for skewness, kurtosis,
//     sample length, and number of strategy trials.
//  2. Stationary Block Bootstrap (Politis-Romano, avg block len 20d) for 95% Sharpe CI.
//  3. Placebo circular-shift permutation p-value testing against random timing luck.
func RunStatisticalAudit(rets []float64, numTrials int, minDSR float64) StatsAudit {
	if len(rets) < 40 {
		return StatsAudit{Status: "FAIL", NumTrials: numTrials}
	}
	if numTrials < 1 {
		numTrials = 1
	}

	m := engine.ComputeMetrics(rets, nil)
	n := float64(len(rets))
	srDaily := m.Sharpe / math.Sqrt(252.0)

	// Expected max Sharpe under null hypothesis across N independent trials
	// E[max(Z)] ~ (1 - gamma)*Phi^-1(1 - 1/N) + gamma*Phi^-1(1 - 1/(N*e))
	const eulerGamma = 0.5772156649
	srStarAnnual := 0.0
	if numTrials > 1 {
		z1 := invNormCDF(1.0 - 1.0/float64(numTrials))
		z2 := invNormCDF(1.0 - 1.0/(float64(numTrials)*math.E))
		// Scale cross-sectional variance of trial Sharpes (~0.25 annualized std)
		srStarAnnual = 0.25 * ((1.0-eulerGamma)*z1 + eulerGamma*z2)
	}
	srStarDaily := srStarAnnual / math.Sqrt(252.0)

	// Non-normal Sharpe variance factor: 1 - skew*SR + ((kurt-1)/4)*SR^2
	denomTerm := 1.0 - m.Skewness*srDaily + ((m.Kurtosis-1.0)/4.0)*srDaily*srDaily
	if denomTerm < 0.05 {
		denomTerm = 0.05
	}
	zScore := ((srDaily - srStarDaily) * math.Sqrt(n-1.0)) / math.Sqrt(denomTerm)
	dsr := normCDF(zScore)

	// Stationary Block Bootstrap (300 resamples, p = 1/20 geometric block length)
	rng := rand.New(rand.NewSource(0xF4151F7))
	const numBoot = 300
	bootSharpes := make([]float64, numBoot)
	buf := make([]float64, len(rets))
	for b := 0; b < numBoot; b++ {
		idx := rng.Intn(len(rets))
		for i := 0; i < len(rets); i++ {
			if i > 0 && rng.Float64() < 0.05 {
				idx = rng.Intn(len(rets))
			} else {
				idx = (idx + 1) % len(rets)
			}
			buf[i] = rets[idx]
		}
		bootSharpes[b] = fastSharpe(buf)
	}
	sort.Float64s(bootSharpes)
	ciLow := bootSharpes[int(math.Floor(float64(numBoot)*0.025))]
	ciHigh := bootSharpes[int(math.Floor(float64(numBoot)*0.975))]

	// Placebo sign-flip block permutation test (tests whether positive mean beats zero-drift null)
	const numPerm = 300
	exceeds := 0
	for p := 0; p < numPerm; p++ {
		sign := 1.0
		for i := 0; i < len(rets); i++ {
			if i%20 == 0 {
				if rng.Float64() < 0.5 {
					sign = -1.0
				} else {
					sign = 1.0
				}
			}
			buf[i] = rets[i] * sign
		}
		if fastSharpe(buf) >= m.Sharpe {
			exceeds++
		}
	}
	pVal := float64(exceeds+1) / float64(numPerm+1)

	status := "PASS"
	if dsr < minDSR || pVal > 0.15 {
		status = "FAIL"
	} else if dsr < minDSR+0.15 || ciLow < 0 {
		status = "WARN"
	}

	return StatsAudit{
		Status:      status,
		DSR:         round2(dsr),
		NumTrials:   numTrials,
		CILow:       round2(ciLow),
		CIMid:       round2(m.Sharpe),
		CIHigh:      round2(ciHigh),
		PlaceboPVal: math.Round(pVal*1000) / 1000,
		Skewness:    round2(m.Skewness),
		Kurtosis:    round2(m.Kurtosis),
	}
}

func fastSharpe(rets []float64) float64 {
	n := float64(len(rets))
	if n < 2 {
		return 0
	}
	var sum, sumSq float64
	for _, r := range rets {
		sum += r
		sumSq += r * r
	}
	mean := sum / n
	variance := (sumSq - n*mean*mean) / (n - 1.0)
	if variance <= 1e-18 {
		return 0
	}
	return (mean / math.Sqrt(variance)) * math.Sqrt(252.0)
}

func normCDF(x float64) float64 {
	return 0.5 * math.Erfc(-x/math.Sqrt2)
}

// Acklam's rational approximation for standard normal inverse CDF.
func invNormCDF(p float64) float64 {
	if p <= 0 {
		return -8
	}
	if p >= 1 {
		return 8
	}
	const (
		a1 = -3.969683028665376e+01
		a2 = 2.209460984245205e+02
		a3 = -2.759285104469687e+02
		a4 = 1.383577518672690e+02
		a5 = -3.066479806614716e+01
		a6 = 2.506628277459239e+00

		b1 = -5.447609879822406e+01
		b2 = 1.615858368580409e+02
		b3 = -1.556989798598866e+02
		b4 = 6.680131188771972e+01
		b5 = -1.328068155288572e+01

		c1 = -7.784894002430293e-03
		c2 = -3.223964580411365e-01
		c3 = -2.400758277161838e+00
		c4 = -2.549732539343734e+00
		c5 = 4.374664141464968e+00
		c6 = 2.938163982698783e+00

		d1 = 7.784695709041462e-03
		d2 = 3.224671290700398e-01
		d3 = 2.445134137142996e+00
		d4 = 3.754408661907416e+00

		pLow  = 0.02425
		pHigh = 1 - pLow
	)
	if p < pLow {
		q := math.Sqrt(-2 * math.Log(p))
		return (((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) / ((((d1*q+d2)*q+d3)*q+d4)*q + 1)
	}
	if p <= pHigh {
		q := p - 0.5
		r := q * q
		return (((((a1*r+a2)*r+a3)*r+a4)*r+a5)*r + a6) * q / (((((b1*r+b2)*r+b3)*r+b4)*r+b5)*r + 1)
	}
	q := math.Sqrt(-2 * math.Log(1-p))
	return -(((((c1*q+c2)*q+c3)*q+c4)*q+c5)*q + c6) / ((((d1*q+d2)*q+d3)*q+d4)*q + 1)
}
