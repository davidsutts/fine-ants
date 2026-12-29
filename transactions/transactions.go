package transactions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ausocean/cloud/datastore"
)

const TypeTransaction = "Transaction"

type Transaction struct {
	ID                 string
	AccountUUID        string
	EffectiveDate      time.Time
	EnteredDate        time.Time
	Description        string
	Amount             float64
	Balance            float64
	Category           string
	StoreID            string
	CategorySource     string
	CategoryConfidence float64
	Hidden             bool
	InternalTransfer   bool `json:"InternalTransfer,omitempty"`
}

const (
	CatUncategorised string = "uncategorised"
	CatMortgage      string = "Mortgage"
	CatWages         string = "Wages"
)

var (
	mortgageCategoryPattern = regexp.MustCompile(`(?i)(mortgage|loan\s*repayment)`)
	wagesCategoryPattern    = regexp.MustCompile(`(?i)\b(payroll|salary|wages?)\b`)
)

// ownAccountNumbers are the account numbers used in transfers between the
// user's own accounts, in any bank format.
var ownAccountNumbers = map[string]struct{}{
	"103025429": {},
	"103026021": {},
	"103034389": {},
	"103035207": {},
	"103035238": {},
	"103042128": {},
}

var accountNumberPattern = regexp.MustCompile(`\d{6,}`)

// IsInternalTransfer reports whether desc describes a transfer between the
// user's own accounts.
func IsInternalTransfer(desc string) bool {
	normalised := strings.Join(strings.Fields(strings.ToLower(desc)), " ")
	for _, num := range accountNumberPattern.FindAllString(normalised, -1) {
		if _, ok := ownAccountNumbers[num]; ok {
			return true
		}
	}
	return false
}

// CategoryForDescription returns an explicit category for descriptions that
// should override automated classification, or an empty string otherwise.
func CategoryForDescription(desc string) string {
	if mortgageCategoryPattern.MatchString(desc) {
		return CatMortgage
	}
	if wagesCategoryPattern.MatchString(desc) {
		return CatWages
	}
	return ""
}

// ApplyCategoryRules applies description-based category overrides to tx and
// reports whether a rule matched.
func ApplyCategoryRules(tx *Transaction) bool {
	cat := CategoryForDescription(tx.Description)
	if cat == "" {
		return false
	}
	if tx.Category != cat {
		tx.Category = cat
		tx.CategorySource = "rule"
		tx.CategoryConfidence = 1
	}
	return true
}

// HideTransfers hides transactions already categorised as transfers. It is
// safe to re-run.
func HideTransfers(ctx context.Context, store datastore.Store) (int, error) {
	txs, err := GetAll(ctx, store)
	if err != nil {
		return 0, err
	}
	updated := 0
	for i := range txs {
		if txs[i].Category != "Transfer" || txs[i].Hidden {
			continue
		}
		if err := txs[i].UpdateHidden(ctx, store, true); err != nil {
			return updated, fmt.Errorf("unable to hide transfer %s: %w", txs[i].ID, err)
		}
		updated++
	}
	return updated, nil
}

// MigrateCategories moves legacy or missing categories onto the explicit
// mortgage and wages categories. It is safe to re-run.
func MigrateCategories(ctx context.Context, store datastore.Store) (int, error) {
	txs, err := GetAll(ctx, store)
	if err != nil {
		return 0, err
	}
	updated := 0
	for i := range txs {
		tx := &txs[i]
		rule := CategoryForDescription(tx.Description)
		target := ""
		source := tx.CategorySource
		confidence := tx.CategoryConfidence
		switch {
		case tx.Category == "Salary":
			target = CatWages
			if source == "" {
				source = "rule"
				confidence = 1
			}
		case rule == CatMortgage && tx.CategorySource != "manual" && (tx.Category == "" || tx.Category == "House" || tx.Category == "Transfer"):
			target = CatMortgage
			source = "rule"
			confidence = 1
		case rule == CatWages && tx.CategorySource != "manual" && (tx.Category == "" || tx.Category == "Work"):
			target = CatWages
			source = "rule"
			confidence = 1
		}
		if target == "" || target == tx.Category {
			continue
		}
		if err := tx.UpdateCategoryMetadata(ctx, store, target, source, confidence); err != nil {
			return updated, fmt.Errorf("unable to update category for %s: %w", tx.ID, err)
		}
		updated++
	}
	return updated, nil
}

// Copy is not currently implemented.
func (s *Transaction) Copy(datastore.Entity) (datastore.Entity, error) {
	return nil, datastore.ErrUnimplemented
}

// GetCache returns nil, indicating no caching.
func (s *Transaction) GetCache() datastore.Cache {
	return nil
}

// TransactionFilter is a filter to apply to a transaction when parsing. The function
// should return true for a transaction to filter out.
type TransactionFilter func(Transaction) bool

func ParseTransactionsFromCSV(data []byte, filters ...TransactionFilter) ([]Transaction, error) {
	r := csv.NewReader(bytes.NewBuffer(data))
	records, err := r.ReadAll()
	if err != nil {
		log.Fatalf("unable to parse transactions with CSV reader: %v", err)
	}

	trans := []Transaction{}
	for _, row := range records[1:] {

		enteredDate, err := time.Parse("2/01/2006", row[1])
		if err != nil {
			return nil, fmt.Errorf("unable to parse entered date: %v", err)
		}

		var effectiveDate time.Time
		if row[0] == "" {
			effectiveDate = enteredDate
		} else {
			effectiveDate, err = time.Parse("2/01/2006", row[0])
			if err != nil {
				return nil, fmt.Errorf("unable to parse effective date: %v", err)
			}
		}

		amount, err := strconv.ParseFloat(strings.ReplaceAll(row[3], "$", ""), 64)
		if err != nil {
			return nil, fmt.Errorf("unable to parse amount as float: %v", err)
		}

		balance, err := strconv.ParseFloat(strings.ReplaceAll(row[4], "$", ""), 64)
		if err != nil {
			return nil, fmt.Errorf("unable to parse balance as float: %v", err)
		}

		t := Transaction{
			EffectiveDate: effectiveDate,
			EnteredDate:   enteredDate,
			Description:   row[2],
			Amount:        amount,
			Balance:       balance,
		}

		trans = append(trans, t)
	}

	return trans, nil
}

func canonicalDate(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func canonicalCents(v float64) int64 {
	return int64(math.Round(v * 100))
}

// NaturalKey uniquely identifies a transaction independent of its description.
type NaturalKey struct {
	AccountUUID   string
	EffectiveDate time.Time
	Amount        float64
	Balance       float64
}

// NaturalKey returns the canonical key used to detect duplicate transactions.
func (t Transaction) NaturalKey() NaturalKey {
	return NaturalKey{
		AccountUUID:   t.AccountUUID,
		EffectiveDate: canonicalDate(t.EffectiveDate),
		Amount:        float64(canonicalCents(t.Amount)) / 100,
		Balance:       float64(canonicalCents(t.Balance)) / 100,
	}
}

// Hash returns the canonical entity ID for the transaction identified by the key.
func (k NaturalKey) Hash() string {
	data := fmt.Appendf(nil, "v2\x00%s\x00%s\x00%d\x00%d",
		k.AccountUUID,
		canonicalDate(k.EffectiveDate).Format(time.DateOnly),
		canonicalCents(k.Amount),
		canonicalCents(k.Balance),
	)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// FilterNew returns the incoming transactions that do not already exist, also
// removing duplicates within incoming. Existing and incoming transactions must
// have their AccountUUID set.
func FilterNew(existing, incoming []Transaction) []Transaction {
	seen := make(map[NaturalKey]struct{}, len(existing)+len(incoming))
	for _, tx := range existing {
		seen[tx.NaturalKey()] = struct{}{}
	}

	filtered := make([]Transaction, 0, len(incoming))
	for _, tx := range incoming {
		key := tx.NaturalKey()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		filtered = append(filtered, tx)
	}
	return filtered
}

func GetTransactionHash(effectiveDate time.Time, amount, balance float64, uuid string) string {
	return (NaturalKey{
		AccountUUID:   uuid,
		EffectiveDate: effectiveDate,
		Amount:        amount,
		Balance:       balance,
	}).Hash()
}

// Create will try to create a transaction.
func (t *Transaction) Create(ctx context.Context, store datastore.Store) error {
	t.ID = t.NaturalKey().Hash()
	key := store.NameKey(TypeTransaction, t.ID)
	return store.Create(ctx, key, t)
}

var classifyURL = "http://localhost:5050/classify"

func (t *Transaction) TryClassify() error {
	type reqFormat struct {
		Description string  `json:"description"`
		Amount      float64 `json:"amount"`
		Label       string  `json:"label"`
		Confidence  float64 `json:"confidence"`
		Error       string  `json:"error"`
	}

	payload := reqFormat{Description: t.Description, Amount: t.Amount}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("unable to marshal classify payload to json: %w", err)
	}
	buf := bytes.NewBuffer(data)

	req, err := http.NewRequest(http.MethodPost, classifyURL, buf)
	if err != nil {
		return fmt.Errorf("unable to create new classify request: %w", err)
	}

	req.Header.Add("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("unable to make classify request: %w", err)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("unable to read response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		err = json.Unmarshal(body, &payload)
		if err != nil {
			return fmt.Errorf("unable to unmarshal response payload: %w", err)
		}
		return fmt.Errorf("endpoint returned error: %d (%s:%s)", resp.StatusCode, resp.Status, payload.Error)
	}

	err = json.Unmarshal(body, &payload)
	if err != nil {
		return fmt.Errorf("unable to unmarshal response payload: %w", err)
	}

	if payload.Label != "" {
		label := payload.Label
		if label == "Salary" {
			label = CatWages
		}
		t.Category = label
		t.CategorySource = "auto"
		t.CategoryConfidence = payload.Confidence
		if label == "Transfer" {
			t.Hidden = true
		}
	}
	return nil
}

func (t *Transaction) UpdateCategoryMetadata(ctx context.Context, store datastore.Store, category, source string, confidence float64) error {
	id := t.ID
	if id == "" {
		id = t.NaturalKey().Hash()
	}
	dst := &Transaction{}
	return store.Update(ctx, store.NameKey(TypeTransaction, id), func(e datastore.Entity) {
		_t, ok := e.(*Transaction)
		if !ok {
			return
		}
		_t.Category = category
		_t.CategorySource = source
		_t.CategoryConfidence = confidence
	}, dst)
}

func (t *Transaction) UpdateStoreID(ctx context.Context, store datastore.Store, storeID string) error {
	id := t.ID
	if id == "" {
		id = t.NaturalKey().Hash()
	}
	dst := &Transaction{}
	err := store.Update(ctx, store.NameKey(TypeTransaction, id), func(e datastore.Entity) {
		_t, ok := e.(*Transaction)
		if !ok {
			return
		}
		_t.StoreID = storeID
	}, dst)
	if err == nil {
		t.StoreID = storeID
	}
	return err
}

func (t *Transaction) UpdateHidden(ctx context.Context, store datastore.Store, hidden bool) error {
	id := t.ID
	if id == "" {
		id = t.NaturalKey().Hash()
	}
	dst := &Transaction{}
	err := store.Update(ctx, store.NameKey(TypeTransaction, id), func(e datastore.Entity) {
		_t, ok := e.(*Transaction)
		if !ok {
			return
		}
		_t.Hidden = hidden
	}, dst)
	if err == nil {
		t.Hidden = hidden
	}
	return err
}

func (t *Transaction) UpdateCategory(ctx context.Context, store datastore.Store, category string) error {
	_, err := t.UpdateCategoryWithResult(ctx, store, category)
	return err
}

func (t *Transaction) UpdateCategoryWithResult(ctx context.Context, store datastore.Store, category string) (*Transaction, error) {
	id := t.ID
	if id == "" {
		id = t.NaturalKey().Hash()
	}

	dst := &Transaction{}
	err := store.Update(ctx, store.NameKey(TypeTransaction, id), func(e datastore.Entity) {
		_t, ok := e.(*Transaction)
		if !ok {
			return
		}
		_t.Category = category
		_t.CategorySource = "manual"
		_t.CategoryConfidence = 0
		if category == "Transfer" {
			_t.Hidden = true
		}
	}, dst)
	if err != nil {
		return nil, err
	}
	return dst, nil
}

func (t *Transaction) GetNextUncategorised(ctx context.Context, store datastore.Store) (*Transaction, error) {
	txs, err := GetAll(ctx, store)
	if err != nil {
		return nil, fmt.Errorf("unable to get all transactions: %v", err)
	}

	found := false
	slices.SortFunc(txs, func(a, b Transaction) int {
		return int(a.EffectiveDate.Sub(b.EffectiveDate).Milliseconds())
	})
	for _, tx := range txs {
		if tx.Hidden {
			continue
		}
		if found == true && tx.Category == "" {
			return &tx, nil
		}
		if tx.ID == t.ID {
			found = true
		}
	}

	return nil, nil
}

func GetAll(ctx context.Context, store datastore.Store) ([]Transaction, error) {
	txs := []Transaction{}
	for offset := 0; ; offset += datastore.MaxKeys {
		q := store.NewQuery(TypeTransaction, false, "ID")
		q.Order("ID")
		q.Limit(datastore.MaxKeys)
		q.Offset(offset)

		page := []Transaction{}
		keys, err := store.GetAll(ctx, q, &page)
		if err != nil {
			return nil, fmt.Errorf("unable to get all transactions: %v", err)
		}
		txs = append(txs, page...)
		if len(keys) < datastore.MaxKeys {
			break
		}
	}
	return txs, nil
}

func DeleteAllTransactionsByAccount(ctx context.Context, store datastore.Store, accountID string) error {
	q := store.NewQuery(TypeTransaction, true, "ID")
	q.FilterField("AccountUUID", "=", accountID)
	keys, err := store.GetAll(ctx, q, nil)
	if err != nil {
		return fmt.Errorf("unable to get all transactions: %v", err)
	}

	for _, k := range keys {
		err := store.Delete(ctx, k)
		if err != nil {
			return fmt.Errorf("unable to delete transaction with key: %s", k)
		}
	}

	return nil
}
