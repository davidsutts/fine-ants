package transactions

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ausocean/cloud/datastore"
)

func TestGetAllPagesBeyondMaxKeys(t *testing.T) {
	ctx := context.Background()
	store, err := datastore.NewStore(ctx, "file", "test", t.TempDir())
	if err != nil {
		t.Fatalf("unable to create store: %v", err)
	}
	datastore.RegisterEntity(TypeTransaction, func() datastore.Entity { return &Transaction{} })

	want := datastore.MaxKeys + 5
	for i := 0; i < want; i++ {
		tx := &Transaction{
			AccountUUID:   "acct",
			EffectiveDate: time.Unix(int64(i), 0).UTC(),
			Amount:        float64(i),
			Balance:       float64(i),
		}
		if err := tx.Create(ctx, store); err != nil {
			t.Fatalf("unable to create transaction: %v", err)
		}
	}

	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatalf("unable to get all transactions: %v", err)
	}
	if len(txs) != want {
		t.Fatalf("expected %d transactions, got %d", want, len(txs))
	}
}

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

func TestFilterNewSkipsExistingAndInFileDuplicates(t *testing.T) {
	date := time.Date(2026, 2, 19, 0, 0, 0, 0, time.UTC)
	existing := Transaction{AccountUUID: "a", EffectiveDate: date, Description: "Payroll Credit CALHN PAYROLL 654988 3111011", Amount: 4622.27, Balance: 141542.72}
	same := Transaction{AccountUUID: "a", EffectiveDate: date, Description: "Payroll Credit CALHN PAYROLL", Amount: 4622.27, Balance: 141542.72}
	other := Transaction{AccountUUID: "a", EffectiveDate: date, Description: "Other", Amount: 1, Balance: 2}

	got := FilterNew([]Transaction{existing}, []Transaction{same, other, other})
	if len(got) != 1 {
		t.Fatalf("expected 1 transaction, got %d", len(got))
	}
	if got[0].Description != other.Description {
		t.Fatalf("expected %q, got %q", other.Description, got[0].Description)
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

func TestNaturalKeyCanonicalisesTimeAndMoney(t *testing.T) {
	now := time.Now().UTC()
	withoutMono := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), time.UTC)
	loc := time.FixedZone("AEST", 10*60*60)

	a := Transaction{AccountUUID: "acct", EffectiveDate: now, Amount: 289.26, Balance: 1000.12}
	b := Transaction{AccountUUID: "acct", EffectiveDate: withoutMono.In(loc), Amount: 289.260000000002, Balance: 1000.1200000000001}

	if a.NaturalKey() != b.NaturalKey() {
		t.Fatalf("natural keys differ: %v != %v", a.NaturalKey(), b.NaturalKey())
	}
	if a.NaturalKey().Hash() != b.NaturalKey().Hash() {
		t.Fatalf("hashes differ: %s != %s", a.NaturalKey().Hash(), b.NaturalKey().Hash())
	}
	if GetTransactionHash(now, a.Amount, a.Balance, "acct") != a.NaturalKey().Hash() {
		t.Fatal("GetTransactionHash does not match NaturalKey hash")
	}
}

func testStore(t *testing.T) datastore.Store {
	t.Helper()
	store, err := datastore.NewStore(context.Background(), "file", "test", t.TempDir())
	if err != nil {
		t.Fatalf("unable to create store: %v", err)
	}
	datastore.RegisterEntity(TypeTransaction, func() datastore.Entity { return &Transaction{} })
	return store
}

func TestCreateUsesCanonicalHashAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	date := time.Date(2026, 5, 19, 0, 0, 0, 0, time.UTC)

	tx := Transaction{AccountUUID: "acct", EffectiveDate: date, Description: "First", Amount: -1.23, Balance: 10}
	if err := tx.Create(ctx, store); err != nil {
		t.Fatalf("unable to create transaction: %v", err)
	}
	if tx.ID != tx.NaturalKey().Hash() {
		t.Fatalf("expected canonical ID %s, got %s", tx.NaturalKey().Hash(), tx.ID)
	}

	duplicate := tx
	duplicate.ID = ""
	duplicate.Description = "Different description format"
	if err := duplicate.Create(ctx, store); err != datastore.ErrEntityExists {
		t.Fatalf("expected ErrEntityExists, got %v", err)
	}

	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatalf("unable to get all transactions: %v", err)
	}
	if len(txs) != 1 {
		t.Fatalf("expected 1 transaction, got %d", len(txs))
	}
}

func TestFilterNewSkipsLegacyIDExisting(t *testing.T) {
	date := time.Date(2026, 2, 19, 0, 0, 0, 0, time.UTC)
	existing := Transaction{
		ID: "legacy-description-hash", AccountUUID: "acct", EffectiveDate: date,
		Description: "Payroll Credit CALHN PAYROLL 654988 3111011", Amount: 4622.27, Balance: 141542.72,
	}
	incoming := Transaction{
		AccountUUID: "acct", EffectiveDate: date.In(time.FixedZone("AEST", 10*60*60)),
		Description: "Payroll Credit CALHN PAYROLL", Amount: 4622.27, Balance: 141542.72,
	}

	if got := FilterNew([]Transaction{existing}, []Transaction{incoming}); len(got) != 0 {
		t.Fatalf("expected no new transactions, got %+v", got)
	}
}

func TestUpdateCategoryUsesCanonicalHashWhenIDMissing(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	tx := Transaction{
		AccountUUID: "acct", EffectiveDate: time.Date(2026, 5, 19, 0, 0, 0, 0, time.UTC),
		Description: "Coffee", Amount: -4.5, Balance: 20,
	}
	if err := tx.Create(ctx, store); err != nil {
		t.Fatalf("unable to create transaction: %v", err)
	}
	tx.ID = ""
	tx.Category = "Dining"
	if err := tx.UpdateCategory(ctx, store, tx.Category); err != nil {
		t.Fatalf("unable to update category: %v", err)
	}

	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatalf("unable to get all transactions: %v", err)
	}
	if len(txs) != 1 || txs[0].Category != "Dining" {
		t.Fatalf("expected category Dining on one transaction, got %+v", txs)
	}
}

func TestTryClassifyStoresSourceAndConfidence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"label":"Dining","confidence":0.91}`)
	}))
	defer srv.Close()
	old := classifyURL
	classifyURL = srv.URL
	defer func() { classifyURL = old }()

	tx := Transaction{Description: "VISA PURCHASE SQ *KOM COFFEE", Amount: -12}
	if err := tx.TryClassify(); err != nil {
		t.Fatal(err)
	}
	if tx.Category != "Dining" || tx.CategorySource != "auto" || tx.CategoryConfidence != 0.91 {
		t.Fatalf("unexpected classification: %+v", tx)
	}
}

func TestUpdateCategorySetsManualSource(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	tx := &Transaction{
		AccountUUID:        "acct",
		EffectiveDate:      time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		Description:        "VISA PURCHASE ALDI STORES 8594",
		Amount:             -10,
		Balance:            100,
		Category:           "Groceries",
		CategorySource:     "auto",
		CategoryConfidence: 0.85,
	}
	if err := tx.Create(ctx, store); err != nil {
		t.Fatal(err)
	}
	if err := tx.UpdateCategory(ctx, store, "Dining"); err != nil {
		t.Fatal(err)
	}
	all, err := GetAll(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Category != "Dining" || all[0].CategorySource != "manual" || all[0].CategoryConfidence != 0 {
		t.Fatalf("unexpected stored transaction: %+v", all)
	}
}
