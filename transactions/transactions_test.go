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

func TestCategoryRulesMatchMortgageAndWages(t *testing.T) {
	tests := []struct {
		desc string
		want string
	}{
		{"LOAN REPAYMENT PP TRANSFER SAVINGS TO LOAN", CatMortgage},
		{"IB TFR 103035238 to 103042128 Mortgage payment", CatMortgage},
		{"Payroll Credit CALHN PAYROLL 654988 3111011", CatWages},
		{"OSKO DIRECT CREDIT OSKO ALAN NOBLE AusOcean salary", CatWages},
		{"Direct Credit SmartSalary 659027 GroupedSS", ""},
		{"VISA PURCHASE ALDI STORES 8594", ""},
	}
	for _, tt := range tests {
		if got := CategoryForDescription(tt.desc); got != tt.want {
			t.Errorf("CategoryForDescription(%q) = %q, want %q", tt.desc, got, tt.want)
		}
	}

	tx := Transaction{Description: "LOAN REPAYMENT PP TRANSFER SAVINGS TO LOAN"}
	if !ApplyCategoryRules(&tx) || tx.Category != CatMortgage || tx.CategorySource != "rule" || tx.CategoryConfidence != 1 {
		t.Fatalf("unexpected transaction after rule: %+v", tx)
	}
}

func TestMigrateCategoriesMovesLegacyValues(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seed := []Transaction{
		{AccountUUID: "acct", EffectiveDate: base, Description: "LOAN REPAYMENT PP TRANSFER SAVINGS TO LOAN", Amount: -2000, Balance: 100, Category: "House"},
		{AccountUUID: "acct", EffectiveDate: base.AddDate(0, 0, 1), Description: "IB TFR 103035238 to 103042128 Mortgage payment", Amount: -2000, Balance: 100, Category: "Transfer"},
		{AccountUUID: "acct", EffectiveDate: base.AddDate(0, 0, 2), Description: "Payroll Credit CALHN PAYROLL 654988 3111011", Amount: 4000, Balance: 100, Category: "Work"},
		{AccountUUID: "acct", EffectiveDate: base.AddDate(0, 0, 3), Description: "Bonus", Amount: 100, Balance: 100, Category: "Salary", CategorySource: "manual", CategoryConfidence: 0.5},
		{AccountUUID: "acct", EffectiveDate: base.AddDate(0, 0, 4), Description: "Direct Credit SmartSalary 659027 GroupedSS", Amount: 300, Balance: 100, Category: "Work"},
		{AccountUUID: "acct", EffectiveDate: base.AddDate(0, 0, 5), Description: "VISA PURCHASE BUNNINGS 557000 8594", Amount: -50, Balance: 100, Category: "House"},
	}
	for i := range seed {
		if err := seed[i].Create(ctx, store); err != nil {
			t.Fatal(err)
		}
	}

	n, err := MigrateCategories(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("expected 4 updated transactions, got %d", n)
	}

	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Transaction{}
	for _, tx := range txs {
		got[tx.Description] = tx
	}
	if got["LOAN REPAYMENT PP TRANSFER SAVINGS TO LOAN"].Category != CatMortgage {
		t.Fatalf("mortgage not migrated: %+v", got["LOAN REPAYMENT PP TRANSFER SAVINGS TO LOAN"])
	}
	if got["IB TFR 103035238 to 103042128 Mortgage payment"].Category != CatMortgage {
		t.Fatalf("mortgage transfer not migrated: %+v", got["IB TFR 103035238 to 103042128 Mortgage payment"])
	}
	if got["Payroll Credit CALHN PAYROLL 654988 3111011"].Category != CatWages {
		t.Fatalf("payroll not migrated: %+v", got["Payroll Credit CALHN PAYROLL 654988 3111011"])
	}
	bonus := got["Bonus"]
	if bonus.Category != CatWages || bonus.CategorySource != "manual" || bonus.CategoryConfidence != 0.5 {
		t.Fatalf("salary rename should preserve metadata: %+v", bonus)
	}
	if got["Direct Credit SmartSalary 659027 GroupedSS"].Category != "Work" {
		t.Fatalf("SmartSalary should remain Work: %+v", got["Direct Credit SmartSalary 659027 GroupedSS"])
	}
	if got["VISA PURCHASE BUNNINGS 557000 8594"].Category != "House" {
		t.Fatalf("unrelated House transaction changed: %+v", got["VISA PURCHASE BUNNINGS 557000 8594"])
	}
}

func TestCategorisingAsTransferHidesTransaction(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	tx := &Transaction{
		AccountUUID:   "acct",
		EffectiveDate: time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC),
		Description:   "MOVED MONEY",
		Amount:        -50,
		Balance:       100,
	}
	if err := tx.Create(ctx, store); err != nil {
		t.Fatal(err)
	}
	if err := tx.UpdateCategory(ctx, store, "Transfer"); err != nil {
		t.Fatal(err)
	}
	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 || txs[0].Category != "Transfer" || !txs[0].Hidden {
		t.Fatalf("expected hidden transfer, got %+v", txs)
	}
}

func TestHideTransfersHidesExistingOnly(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	base := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	seed := []Transaction{
		{AccountUUID: "acct", EffectiveDate: base, Description: "Transfer tx", Amount: -10, Balance: 100, Category: "Transfer"},
		{AccountUUID: "acct", EffectiveDate: base.AddDate(0, 0, 1), Description: "Coffee", Amount: -5, Balance: 90, Category: "Dining"},
		{AccountUUID: "acct", EffectiveDate: base.AddDate(0, 0, 2), Description: "Hidden transfer", Amount: -15, Balance: 80, Category: "Transfer", Hidden: true},
	}
	for i := range seed {
		if err := seed[i].Create(ctx, store); err != nil {
			t.Fatal(err)
		}
	}
	n, err := HideTransfers(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected 1 newly hidden transfer, got %d", n)
	}
	txs, err := GetAll(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range txs {
		wantHidden := tx.Category == "Transfer"
		if tx.Hidden != wantHidden {
			t.Fatalf("unexpected hidden state for %q: %+v", tx.Description, tx)
		}
	}
}
