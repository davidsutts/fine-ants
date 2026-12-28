package stores

import (
	"testing"
)

func TestNormaliseDescriptor(t *testing.T) {
	tests := []struct {
		desc    string
		wantKey string
		wantCard string
		wantGeneric bool
	}{
		{"VISA PURCHASE ALDI STORES              8594", "ALDI STORES", "8594", false},
		{"VISA PURCHASE SQ *WEST BEACH SOCIAL    8594", "SQ *WEST BEACH SOCIAL", "8594", true},
		{"VISA PURCHASE PAYPAL *WELECTRON        8594", "PAYPAL *WELECTRON", "8594", true},
		{"VISA PURCHASE", "", "", true},
		{"EFTPOS PURCHASE GLOBIRD ENERGY", "GLOBIRD ENERGY", "", false},
		{"OSKO DIRECT CREDIT OSKO ALAN NOBLE AusOcean salary", "OSKO ALAN NOBLE AUSOCEAN SALARY", "", false},
		{"IB TFR 103035238 TO 103034389 Payday", "103035238 TO 103034389 PAYDAY", "", false},
	}
	for _, tt := range tests {
		key, card, _, generic := NormaliseDescriptor(tt.desc)
		if key != tt.wantKey || card != tt.wantCard || generic != tt.wantGeneric {
			t.Fatalf("%q: got key=%q card=%q generic=%v want key=%q card=%q generic=%v", tt.desc, key, card, generic, tt.wantKey, tt.wantCard, tt.wantGeneric)
		}
	}
}

func TestMatchRulePrefersSpecificCard(t *testing.T) {
	rules := []Rule{
		{ID: "1", StoreID: "store-work", DescriptorKey: "BUNNINGS", CardLast4: "8594"},
		{ID: "2", StoreID: "store-house", DescriptorKey: "BUNNINGS", CardLast4: "8271"},
	}
	got := ResolveStoreID("VISA PURCHASE BUNNINGS 484000          8594", "acct", rules)
	if got != "store-work" {
		t.Fatalf("got %q want store-work", got)
	}
	got = ResolveStoreID("VISA PURCHASE BUNNINGS 354000          8271", "acct", rules)
	if got != "store-house" {
		t.Fatalf("got %q want store-house", got)
	}
}

func TestSuggestUsesHistory(t *testing.T) {
	stores := map[string]Store{"s1": {ID: "s1", Name: "Aldi"}}
	rules := []Rule{{ID: "r1", StoreID: "s1", DescriptorKey: "ALDI STORES", Exact: true}}
	prior := []struct {
		Description string
		AccountUUID string
		Amount      float64
		StoreID     string
	}{{Description: "VISA PURCHASE ALDI STORES              8594", AccountUUID: "a", Amount: -10, StoreID: "s1"}}
	s := Suggest("VISA PURCHASE ALDI STORES              8594", "a", rules, stores, prior)
	if len(s) == 0 || s[0].StoreID != "s1" {
		t.Fatalf("expected s1 suggestion, got %+v", s)
	}
}
