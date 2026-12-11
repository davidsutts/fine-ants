package main

import (
	"testing"

	"github.com/davidsutts/fine-ants/transactions"
)

func TestIsInternalTransferTransaction(t *testing.T) {
	tests := []struct {
		desc string
		want bool
	}{
		{"IB TFR 103035238 TO 103034389", true},
		{"IB TFR 103035238 to 103035207", true},
		{"IB TFR 103035207 to 103025429", true},
		{"IB TFR 103035238 TO 103042128 Mortgage payment", true},
		{"ib tfr   103035238   to   103034389", true},
		{"IB TFR to 015310 213053683 Prime", false},
		{"OSKO TFR TO ANNABEL POUSTIE", false},
		{"VISA PURCHASE ALDI STORES 8594", false},
	}

	for _, tt := range tests {
		got := isInternalTransferTransaction(transactions.Transaction{Description: tt.desc})
		if got != tt.want {
			t.Errorf("isInternalTransferTransaction(%q) = %v, want %v", tt.desc, got, tt.want)
		}
	}
}
