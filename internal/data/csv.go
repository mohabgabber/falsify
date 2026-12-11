package data

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// LoadCSVSeries reads a standard OHLCV CSV file (Date,Open,High,Low,Close[,Volume])
// and returns sorted bars plus any hygiene warnings.
func LoadCSVSeries(path string) (string, []Bar, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()

	symbol := strings.ToUpper(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	bars, err := ParseCSV(f)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", symbol, err)
	}
	return symbol, bars, nil
}

// ParseCSV parses OHLCV CSV rows from an io.Reader.
func ParseCSV(r io.Reader) ([]Bar, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	col := make(map[string]int, len(header))
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, req := range []string{"date", "open", "high", "low", "close"} {
		if _, ok := col[req]; !ok {
			return nil, fmt.Errorf("missing required column %q", req)
		}
	}
	volIdx, hasVol := col["volume"]

	var bars []Bar
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		dt, err := time.Parse("2006-01-02", strings.TrimSpace(rec[col["date"]]))
		if err != nil {
			continue
		}
		o, err1 := strconv.ParseFloat(strings.TrimSpace(rec[col["open"]]), 64)
		h, err2 := strconv.ParseFloat(strings.TrimSpace(rec[col["high"]]), 64)
		l, err3 := strconv.ParseFloat(strings.TrimSpace(rec[col["low"]]), 64)
		c, err4 := strconv.ParseFloat(strings.TrimSpace(rec[col["close"]]), 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || c <= 0 || o <= 0 {
			continue
		}
		var vol float64
		if hasVol && volIdx < len(rec) {
			vol, _ = strconv.ParseFloat(strings.TrimSpace(rec[volIdx]), 64)
		}
		bars = append(bars, Bar{Date: dt, Open: o, High: h, Low: l, Close: c, Volume: vol})
	}
	if len(bars) < 2 {
		return nil, fmt.Errorf("fewer than 2 valid OHLCV rows found")
	}
	sort.Slice(bars, func(i, j int) bool { return bars[i].Date.Before(bars[j].Date) })
	return bars, nil
}

// MergeSymbol overlays or appends an imported symbol onto an existing MarketData
// aligned to overlapping trading dates.
func (m *MarketData) MergeSymbol(symbol, assetClass string, imported []Bar) error {
	if len(imported) < 30 {
		return fmt.Errorf("imported series %s has fewer than 30 bars", symbol)
	}
	byDate := make(map[string]Bar, len(imported))
	for _, b := range imported {
		byDate[b.Date.Format("2006-01-02")] = b
	}
	aligned := make([]Bar, len(m.Dates))
	var last Bar
	matched := 0
	for i, d := range m.Dates {
		key := d.Format("2006-01-02")
		if b, ok := byDate[key]; ok {
			aligned[i] = b
			last = b
			matched++
		} else if last.Close > 0 {
			// forward-fill only non-trading holiday gaps
			aligned[i] = Bar{Date: d, Open: last.Close, High: last.Close, Low: last.Close, Close: last.Close, Volume: 0}
		} else {
			aligned[i] = Bar{Date: d, Open: imported[0].Open, High: imported[0].High, Low: imported[0].Low, Close: imported[0].Close, Volume: 0}
		}
	}
	if matched < 20 {
		return fmt.Errorf("imported series %s overlaps fewer than 20 dates with active vault", symbol)
	}
	exists := false
	for idx, s := range m.Symbols {
		if s == symbol {
			exists = true
			m.Meta[idx] = InstrumentMeta{
				Symbol:      symbol,
				AssetClass:  assetClass,
				StartDate:   imported[0].Date.Format("2006-01-02"),
				EndDate:     imported[len(imported)-1].Date.Format("2006-01-02"),
				Bars:        len(imported),
				CorpActions: "Imported CSV",
				Health:      "OK",
				Source:      "Local CSV Import",
			}
			break
		}
	}
	if !exists {
		m.Symbols = append(m.Symbols, symbol)
		m.Meta = append(m.Meta, InstrumentMeta{
			Symbol:      symbol,
			AssetClass:  assetClass,
			StartDate:   imported[0].Date.Format("2006-01-02"),
			EndDate:     imported[len(imported)-1].Date.Format("2006-01-02"),
			Bars:        len(imported),
			CorpActions: "Imported CSV",
			Health:      "OK",
			Source:      "Local CSV Import",
		})
	}
	m.Bars[symbol] = aligned
	return nil
}
