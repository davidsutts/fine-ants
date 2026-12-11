package transactions

import (
	"testing"
	"time"
)

func TestNaturalKeyIgnoresDescription(t *testing.T) {
	date := time.Date(2026, 2, 19, 0, 0, 0, 0, time.UTC)
	old := Transaction{
		AccountUUID:   "acct",
		EffectiveDate: date,
		Description:   "Payroll Credit CALHN PAYROLL 654988 3111011",
		Amount:        4622.27,
		Balance:       141542.72,
	}
	new := Transaction{
		AccountUUID:   "acct",
		EffectiveDate: date,
		Description:   "Payroll Credit CALHN PAYROLL",
		Amount:        4622.27,
		Balance:       141542.72,
	}

	if old.NaturalKey() != new.NaturalKey() {
		t.Fatalf("natural keys differ: %v != %v", old.NaturalKey(), new.NaturalKey())
	}

	oldHash := GetTransactionHash(old.EffectiveDate, old.Amount, old.Balance, old.AccountUUID)
	newHash := GetTransactionHash(new.EffectiveDate, new.Amount, new.Balance, new.AccountUUID)
	if oldHash != newHash {
		t.Fatalf("hashes differ: %s != %s", oldHash, newHash)
	}
}

func TestNaturalKeyIncludesAccount(t *testing.T) {
	date := time.Date(2026, 2, 19, 0, 0, 0, 0, time.UTC)
	a := Transaction{AccountUUID: "a", EffectiveDate: date, Amount: 1, Balance: 2}
	b := Transaction{AccountUUID: "b", EffectiveDate: date, Amount: 1, Balance: 2}

	if a.NaturalKey() == b.NaturalKey() {
		t.Fatal("expected natural keys to differ for different accounts")
	}
}
