package transactions

import (
	"context"
	"testing"
	"time"

	"github.com/ausocean/cloud/datastore"
)

func putLegacy(t *testing.T, store datastore.Store, tx Transaction, id string) {
	t.Helper()
	tx.ID = id
	if _, err := store.Put(context.Background(), store.NameKey(TypeTransaction, id), &tx); err != nil {
		t.Fatalf("unable to put transaction %s: %v", id, err)
	}
}

func seedMigrationStore(t *testing.T) (datastore.Store, NaturalKey) {
	t.Helper()
	store := testStore(t)
	date := time.Date(2026, 5, 19, 0, 0, 0, 0, time.UTC)

	dupKey := (Transaction{
		AccountUUID: "acct", EffectiveDate: date, Amount: -260, Balance: 1644.18,
	}).NaturalKey()
	putLegacy(t, store, Transaction{
		AccountUUID: "acct", EffectiveDate: date, Description: "VISA PURCHASE SP ADELAIDE SCUBA        8594",
		Amount: -260, Balance: 1644.18, Category: "",
	}, "legacy-long")
	putLegacy(t, store, Transaction{
		AccountUUID: "acct", EffectiveDate: date, Description: "VISA PURCHASE SP ADELAIDE",
		Amount: -260, Balance: 1644.18, Category: "Work",
	}, "legacy-short")

	canonical := Transaction{
		AccountUUID: "acct", EffectiveDate: date, Description: "Payroll Credit CALHN PAYROLL",
		Amount: 4622.27, Balance: 141542.72, Category: "Salary",
	}
	canonical.ID = canonical.NaturalKey().Hash()
	if _, err := store.Put(context.Background(), store.NameKey(TypeTransaction, canonical.ID), &canonical); err != nil {
		t.Fatalf("unable to put canonical transaction: %v", err)
	}
	return store, dupKey
}

func TestMigrateTransactionIDsDryRun(t *testing.T) {
	ctx := context.Background()
	store, _ := seedMigrationStore(t)

	var conflicts int
	res, err := MigrateTransactionIDs(ctx, store, MigrationOptions{
		OnConflict: func(Conflict) { conflicts++ },
	})
	if err != nil {
		t.Fatalf("unable to run migration: %v", err)
	}
	if res.Total != 3 || res.Groups != 2 || res.DuplicateGroups != 1 || res.DuplicatesDeleted != 1 || res.Rekeyed != 1 {
		t.Fatalf("unexpected dry-run result: %+v", res)
	}
	if conflicts != 0 {
		t.Fatalf("expected 0 conflicts, got %d", conflicts)
	}

	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatalf("unable to get all transactions: %v", err)
	}
	if len(txs) != 3 {
		t.Fatalf("dry run modified store: got %d transactions", len(txs))
	}
}

func TestMigrateTransactionIDsApplyAndIdempotent(t *testing.T) {
	ctx := context.Background()
	store, dupKey := seedMigrationStore(t)

	res, err := MigrateTransactionIDs(ctx, store, MigrationOptions{Apply: true})
	if err != nil {
		t.Fatalf("unable to run migration: %v", err)
	}
	if res.DuplicatesDeleted != 1 || res.Rekeyed != 1 || res.RemainingDuplicates != 0 || res.NonCanonicalIDs != 0 {
		t.Fatalf("unexpected apply result: %+v", res)
	}

	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatalf("unable to get all transactions: %v", err)
	}
	if len(txs) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(txs))
	}
	found := false
	for _, tx := range txs {
		if tx.NaturalKey() != dupKey {
			continue
		}
		found = true
		if tx.ID != dupKey.Hash() {
			t.Fatalf("expected canonical ID %s, got %s", dupKey.Hash(), tx.ID)
		}
		if tx.Description != "VISA PURCHASE SP ADELAIDE SCUBA        8594" {
			t.Fatalf("unexpected surviving description %q", tx.Description)
		}
		if tx.Category != "Work" {
			t.Fatalf("expected merged category Work, got %q", tx.Category)
		}
	}
	if !found {
		t.Fatal("surviving transaction not found")
	}

	again, err := MigrateTransactionIDs(ctx, store, MigrationOptions{Apply: true})
	if err != nil {
		t.Fatalf("unable to re-run migration: %v", err)
	}
	if again.DuplicateGroups != 0 || again.Rekeyed != 0 || again.RemainingDuplicates != 0 || again.NonCanonicalIDs != 0 {
		t.Fatalf("migration is not idempotent: %+v", again)
	}
}

func TestMigrateReportsCategoryConflicts(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	date := time.Date(2026, 5, 19, 0, 0, 0, 0, time.UTC)

	putLegacy(t, store, Transaction{
		AccountUUID: "acct", EffectiveDate: date, Description: "Longer description",
		Amount: -10, Balance: 100, Category: "Work",
	}, "legacy-long")
	putLegacy(t, store, Transaction{
		AccountUUID: "acct", EffectiveDate: date, Description: "Short",
		Amount: -10, Balance: 100, Category: "Salary",
	}, "legacy-short")

	var conflicts []Conflict
	res, err := MigrateTransactionIDs(ctx, store, MigrationOptions{
		OnConflict: func(c Conflict) { conflicts = append(conflicts, c) },
	})
	if err != nil {
		t.Fatalf("unable to run migration: %v", err)
	}
	if res.DuplicateGroups != 1 || len(conflicts) != 1 {
		t.Fatalf("expected 1 duplicate group and 1 conflict, got %+v and %d", res, len(conflicts))
	}
	if conflicts[0].ChosenCategory != "Work" || conflicts[0].Duplicate.Category != "Salary" {
		t.Fatalf("unexpected conflict: %+v", conflicts[0])
	}
}

func TestRekeyMergesCategoryOnCollision(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	date := time.Date(2026, 5, 19, 0, 0, 0, 0, time.UTC)

	canonical := Transaction{
		AccountUUID: "acct", EffectiveDate: date, Description: "short",
		Amount: -10, Balance: 100, Category: "",
	}
	wantID := canonical.NaturalKey().Hash()
	canonical.ID = wantID
	if _, err := store.Put(ctx, store.NameKey(TypeTransaction, wantID), &canonical); err != nil {
		t.Fatalf("unable to put canonical transaction: %v", err)
	}

	legacy := Transaction{
		AccountUUID: "acct", EffectiveDate: date, Description: "longer description",
		Amount: -10, Balance: 100, Category: "Dining",
	}
	legacy.ID = "legacy-id"
	putLegacy(t, store, legacy, legacy.ID)

	if err := rekey(ctx, store, legacy, wantID); err != nil {
		t.Fatalf("unable to rekey: %v", err)
	}

	var got Transaction
	if err := store.Get(ctx, store.NameKey(TypeTransaction, wantID), &got); err != nil {
		t.Fatalf("unable to get canonical transaction: %v", err)
	}
	if got.Category != "Dining" {
		t.Fatalf("expected category Dining, got %q", got.Category)
	}
	if err := store.Get(ctx, store.NameKey(TypeTransaction, "legacy-id"), &got); err != datastore.ErrNoSuchEntity {
		t.Fatalf("expected legacy transaction deleted, got %v", err)
	}
}
