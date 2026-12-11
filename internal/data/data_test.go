package data

import (
	"strings"
	"testing"
)

func TestSyntheticVaultValidAndDeterministic(t *testing.T) {
	a := GenerateSyntheticVault(0xF4151F7)
	b := GenerateSyntheticVault(0xF4151F7)
	if a.Len() < 3000 {
		t.Fatalf("expected >= 3000 trading days, got %d", a.Len())
	}
	if issues := Validate(a); len(issues) > 0 {
		t.Fatalf("synthetic vault hygiene issues: %v", issues)
	}
	if a.Bars["SPY"][a.Len()-1].Close != b.Bars["SPY"][b.Len()-1].Close {
		t.Fatal("synthetic vault is not deterministic for identical seed")
	}
}

func TestMarketViewPanicsOnFutureAccess(t *testing.T) {
	md := GenerateSyntheticVault(42)
	view := NewMarketView(md, 100)
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic when reading t+1 from MarketView")
		}
	}()
	_ = view.CloseAt("SPY", 101)
}

func TestCloneWithFutureShockPreservesHistory(t *testing.T) {
	md := GenerateSyntheticVault(42)
	cut := 500
	shocked := md.CloneWithFutureShock(cut, 10.0)
	if shocked.Bars["SPY"][cut].Close != md.Bars["SPY"][cut].Close {
		t.Fatal("cutoff bar itself was mutated")
	}
	if shocked.Bars["SPY"][cut+1].Close == md.Bars["SPY"][cut+1].Close {
		t.Fatal("future bar was not shocked")
	}
}

func TestParseAndMergeCSV(t *testing.T) {
	md := GenerateSyntheticVault(42)
	var sb strings.Builder
	sb.WriteString("Date,Open,High,Low,Close,Volume\n")
	for i := 0; i < 60; i++ {
		b := md.Bars["SPY"][i]
		sb.WriteString(b.Date.Format("2006-01-02") + ",100.0,101.0,99.0,100.5,1000000\n")
	}
	bars, err := ParseCSV(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatalf("ParseCSV failed: %v", err)
	}
	if len(bars) != 60 {
		t.Fatalf("expected 60 bars, got %d", len(bars))
	}
	if err := md.MergeSymbol("TESTCSV", "Custom", bars); err != nil {
		t.Fatalf("MergeSymbol failed: %v", err)
	}
	if issues := Validate(md); len(issues) > 0 {
		t.Fatalf("merged vault hygiene failed: %v", issues)
	}
}
