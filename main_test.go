package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ausocean/cloud/datastore"
	"github.com/davidsutts/fine-ants/accounts"
	"github.com/davidsutts/fine-ants/stores"
	"github.com/davidsutts/fine-ants/transactions"
	"github.com/gofiber/fiber/v2"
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

func TestIdentifyTransactionCreatesStoreAndAppliesRule(t *testing.T) {
	app, svc := newTestApp(t)
	date := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	tx := &transactions.Transaction{
		AccountUUID:   "acct",
		EffectiveDate: date,
		Description:   "VISA PURCHASE ALDI STORES              8594",
		Amount:        -13.95,
		Balance:       578.98,
	}
	if err := tx.Create(context.Background(), svc.store); err != nil {
		t.Fatal(err)
	}
	tx2 := &transactions.Transaction{
		AccountUUID:   "acct",
		EffectiveDate: date.AddDate(0, 0, 1),
		Description:   "VISA PURCHASE ALDI STORES              8594",
		Amount:        -17.91,
		Balance:       561.07,
	}
	if err := tx2.Create(context.Background(), svc.store); err != nil {
		t.Fatal(err)
	}

	body := `{"transactionID":"` + tx.ID + `","newStoreName":"Aldi Marion","createRule":true,"exact":true,"cardLast4":"8594"}`
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/transaction/identify", strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	all, err := transactions.GetAll(context.Background(), svc.store)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range all {
		if got.StoreID == "" {
			t.Fatalf("expected both transactions to have a store: %+v", got)
		}
	}
	dataResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/store/get-all", nil))
	if err != nil {
		t.Fatal(err)
	}
	var data storeData
	if err := json.NewDecoder(dataResp.Body).Decode(&data); err != nil {
		t.Fatal(err)
	}
	if len(data.Stores) != 1 || data.Stores[0].Name != "Aldi Marion" || len(data.Rules) != 1 {
		t.Fatalf("unexpected store data: %+v", data)
	}
}

func newTestApp(t *testing.T) (*fiber.App, *service) {
	t.Helper()
	ctx := context.Background()
	st, err := datastore.NewStore(ctx, "file", "test", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := &service{store: st}
	registerEntities(st)
	app := fiber.New()
	svc.registerEndpoints(app)
	return app, svc
}

func TestParseUploadUsesManualCSVBalances(t *testing.T) {
	app, svc := newTestApp(t)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "statement.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.Write([]byte("Date,Description,Amount,Balance,State,Status\n" +
		"30/12/2026,Latest transaction,6300,6299.18,Pending,Completed\n" +
		"02/11/2025,Earliest transaction,35000,0,Pending,Completed\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("account", "11111111-1111-1111-1111-111111111111"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/transaction/parse", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	all, err := transactions.GetAll(context.Background(), svc.store)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 transactions, got %+v", all)
	}
	balances := make(map[string]float64, len(all))
	for _, tx := range all {
		balances[tx.Description] = tx.Balance
	}
	if balances["Earliest transaction"] != 0 || balances["Latest transaction"] != 6299.18 {
		t.Fatalf("manual balances were changed: %+v", balances)
	}

	getResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/transaction/get-all", nil))
	if err != nil {
		t.Fatal(err)
	}
	var ordered []transactions.Transaction
	if err := json.NewDecoder(getResp.Body).Decode(&ordered); err != nil {
		t.Fatal(err)
	}
	if len(ordered) != 2 || ordered[0].Description != "Earliest transaction" || ordered[0].Balance != 0 || ordered[1].Description != "Latest transaction" || ordered[1].Balance != 6299.18 {
		t.Fatalf("API order or balances changed: %+v", ordered)
	}
}

func TestParseUploadRequiresBalanceColumn(t *testing.T) {
	app, svc := newTestApp(t)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "statement.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.Write([]byte("Date,Description,Amount,State,Status\n" +
		"02/11/2025,Missing balance,100,Pending,Completed\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("account", "11111111-1111-1111-1111-111111111111"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/transaction/parse", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	all, err := transactions.GetAll(context.Background(), svc.store)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("expected no transactions for invalid CSV, got %+v", all)
	}
}

func TestAccountsPersistThroughAPI(t *testing.T) {
	app, _ := newTestApp(t)

	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/accounts/update", strings.NewReader(`[{"UUID":"","Name":"Everyday"}]`)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	var created []accounts.Account
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 || created[0].UUID == "" || created[0].Name != "Everyday" {
		t.Fatalf("unexpected created accounts: %+v", created)
	}

	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/api/accounts/get-all", nil))
	if err != nil {
		t.Fatal(err)
	}
	var saved []accounts.Account
	if err := json.NewDecoder(resp.Body).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].UUID != created[0].UUID || saved[0].Name != "Everyday" {
		t.Fatalf("unexpected saved accounts: %+v", saved)
	}

	resp, err = app.Test(httptest.NewRequest(http.MethodPost, "/api/accounts/update", strings.NewReader(`[{"UUID":"`+created[0].UUID+`","Name":"Renamed"}]`)))
	if err != nil {
		t.Fatal(err)
	}
	var updated []accounts.Account
	if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if len(updated) != 1 || updated[0].Name != "Renamed" {
		t.Fatalf("unexpected updated accounts: %+v", updated)
	}

	resp, err = app.Test(httptest.NewRequest(http.MethodPost, "/api/accounts/delete/"+created[0].UUID, nil))
	if err != nil {
		t.Fatal(err)
	}
	var remaining []accounts.Account
	if err := json.NewDecoder(resp.Body).Decode(&remaining); err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected account to be deleted, got %+v", remaining)
	}
}

func TestStoreGroupsAndSuggestEndpoints(t *testing.T) {
	app, svc := newTestApp(t)
	ctx := context.Background()
	date := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	tx := &transactions.Transaction{
		AccountUUID:   "acct",
		EffectiveDate: date,
		Description:   "VISA PURCHASE SQ *GAWLER &",
		Amount:        -4,
		Balance:       100,
	}
	if err := tx.Create(ctx, svc.store); err != nil {
		t.Fatal(err)
	}

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/store/groups", nil))
	if err != nil {
		t.Fatal(err)
	}
	var groups []storeGroup
	if err := json.NewDecoder(resp.Body).Decode(&groups); err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].DescriptorKey != "SQ *GAWLER &" || !groups[0].Generic {
		t.Fatalf("unexpected groups: %+v", groups)
	}

	suggestResp, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/store/suggest", strings.NewReader(`{"Description":"VISA PURCHASE SQ *GAWLER &","AccountUUID":"acct"}`)))
	if err != nil {
		t.Fatal(err)
	}
	var suggestions []stores.Suggestion
	if err := json.NewDecoder(suggestResp.Body).Decode(&suggestions); err != nil {
		t.Fatal(err)
	}
	if len(suggestions) != 0 {
		t.Fatalf("expected no suggestions, got %+v", suggestions)
	}
}

func TestHideTransactionPersistsAndExcludesFromGroups(t *testing.T) {
	app, svc := newTestApp(t)
	ctx := context.Background()
	tx := &transactions.Transaction{
		AccountUUID:   "acct",
		EffectiveDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		Description:   "OLD BANK TRANSFER",
		Amount:        -20,
		Balance:       80,
	}
	if err := tx.Create(ctx, svc.store); err != nil {
		t.Fatal(err)
	}

	body := `{"ID":"` + tx.ID + `","hidden":true}`
	resp, err := app.Test(httptest.NewRequest(http.MethodPost, "/api/transaction/hide", strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	all, err := transactions.GetAll(ctx, svc.store)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || !all[0].Hidden {
		t.Fatalf("expected hidden transaction, got %+v", all)
	}

	groupsResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/store/groups", nil))
	if err != nil {
		t.Fatal(err)
	}
	var groups []storeGroup
	if err := json.NewDecoder(groupsResp.Body).Decode(&groups); err != nil {
		t.Fatal(err)
	}
	if len(groups) != 0 {
		t.Fatalf("expected hidden transaction to be excluded from groups, got %+v", groups)
	}
}
