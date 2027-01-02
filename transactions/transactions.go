package transactions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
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
	ProjectID          string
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

// ParseTransactionsFromCSV parses a statement using the Balance value supplied
// in each CSV row. It does not calculate or overwrite transaction balances.
func ParseTransactionsFromCSV(data []byte, filters ...TransactionFilter) ([]Transaction, error) {
	r := csv.NewReader(bytes.NewReader(data))
	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("unable to parse transactions with CSV reader: %w", err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("CSV file is empty")
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("CSV file has no data rows")
	}

	// Locate columns by name so both statement formats work regardless of
	// column order or insignificant whitespace in the header.
	column := func(names ...string) int {
		for i, heading := range records[0] {
			heading = strings.TrimPrefix(heading, "\uFEFF")
			normalised := strings.NewReplacer(" ", "", "_", "", "-", "").Replace(strings.ToLower(strings.TrimSpace(heading)))
			for _, name := range names {
				if normalised == name {
					return i
				}
			}
		}
		return -1
	}

	dateIdx := column("date", "effectivedate")
	enteredDateIdx := column("entereddate")
	descriptionIdx := column("description", "transactiondescription")
	amountIdx := column("amount")
	balanceIdx := column("balance")
	if dateIdx < 0 || descriptionIdx < 0 || amountIdx < 0 || balanceIdx < 0 {
		return nil, fmt.Errorf("unsupported CSV format: expected Date, Description, Amount, and Balance columns")
	}

	maxIdx := dateIdx
	for _, idx := range []int{enteredDateIdx, descriptionIdx, amountIdx, balanceIdx} {
		if idx > maxIdx {
			maxIdx = idx
		}
	}

	parseDate := func(value string) (time.Time, error) {
		return time.Parse("2/01/2006", strings.TrimSpace(value))
	}
	parseMoney := func(value string) (float64, error) {
		value = strings.TrimSpace(value)
		value = strings.ReplaceAll(value, "$", "")
		value = strings.ReplaceAll(value, ",", "")
		if strings.HasPrefix(value, "(") && strings.HasSuffix(value, ")") {
			value = "-" + strings.TrimSuffix(strings.TrimPrefix(value, "("), ")")
		}
		return strconv.ParseFloat(value, 64)
	}

	trans := make([]Transaction, 0, len(records)-1)
	for rowIdx, row := range records[1:] {
		empty := true
		for _, field := range row {
			if strings.TrimSpace(field) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		if len(row) <= maxIdx {
			return nil, fmt.Errorf("CSV row %d has %d columns; expected at least %d", rowIdx+2, len(row), maxIdx+1)
		}

		var effectiveDate, enteredDate time.Time
		if enteredDateIdx >= 0 && strings.TrimSpace(row[enteredDateIdx]) != "" {
			enteredDate, err = parseDate(row[enteredDateIdx])
			if err != nil {
				return nil, fmt.Errorf("unable to parse entered date '%s': %w", row[enteredDateIdx], err)
			}
		}
		if strings.TrimSpace(row[dateIdx]) == "" {
			if enteredDate.IsZero() {
				return nil, fmt.Errorf("CSV row %d has no date", rowIdx+2)
			}
			effectiveDate = enteredDate
		} else {
			effectiveDate, err = parseDate(row[dateIdx])
			if err != nil {
				return nil, fmt.Errorf("unable to parse date '%s': %w", row[dateIdx], err)
			}
		}
		if enteredDate.IsZero() {
			enteredDate = effectiveDate
		}

		amount, err := parseMoney(row[amountIdx])
		if err != nil {
			return nil, fmt.Errorf("unable to parse amount '%s' as float: %w", row[amountIdx], err)
		}
		balance, err := parseMoney(row[balanceIdx])
		if err != nil {
			return nil, fmt.Errorf("unable to parse balance '%s' as float: %w", row[balanceIdx], err)
		}

		trans = append(trans, Transaction{
			EffectiveDate: effectiveDate,
			EnteredDate:   enteredDate,
			Description:   row[descriptionIdx],
			Amount:        amount,
			Balance:       balance,
		})
	}

	if len(filters) > 0 {
		filtered := trans[:0]
		for _, tx := range trans {
			skip := false
			for _, filter := range filters {
				if filter(tx) {
					skip = true
					break
				}
			}
			if !skip {
				filtered = append(filtered, tx)
			}
		}
		trans = filtered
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
	defer resp.Body.Close()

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

type ReclassificationResult struct {
	Updated int `json:"updated"`
	Failed  int `json:"failed"`
}

func ReclassifyTransactions(ctx context.Context, store datastore.Store) (ReclassificationResult, error) {
	txs, err := GetAll(ctx, store)
	if err != nil {
		return ReclassificationResult{}, fmt.Errorf("unable to get all transactions: %w", err)
	}

	result := ReclassificationResult{}
	for i := range txs {
		tx := &txs[i]
		if tx.CategorySource == "manual" {
			continue
		}

		previousCategory := tx.Category
		previousSource := tx.CategorySource
		previousConfidence := tx.CategoryConfidence
		previousHidden := tx.Hidden

		if !ApplyCategoryRules(tx) {
			if err := tx.TryClassify(); err != nil {
				result.Failed++
				continue
			}
			if tx.CategorySource != "auto" {
				continue
			}
		}

		if tx.Category == previousCategory && tx.CategorySource == previousSource &&
			tx.CategoryConfidence == previousConfidence && tx.Hidden == previousHidden {
			continue
		}
		if err := tx.UpdateCategoryMetadata(ctx, store, tx.Category, tx.CategorySource, tx.CategoryConfidence); err != nil {
			result.Failed++
			continue
		}
		result.Updated++
	}

	return result, nil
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
		if category == "Transfer" {
			_t.Hidden = true
		}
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

// UpdateProjectID assigns or unassigns a project to this transaction.
func (t *Transaction) UpdateProjectID(ctx context.Context, store datastore.Store, projectID string) error {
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
		_t.ProjectID = projectID
	}, dst)
	if err == nil {
		t.ProjectID = projectID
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

// ReorderSameDayByBalanceChain reorders transactions that share an account and
// effective date so they follow the running-balance chain implied by the
// statement's Balance column. For a statement supplied in chronological order,
// each row's Balance equals the previous row's Balance plus its own Amount, so
// the original row order can be reconstructed from those two fields alone.
//
// The input must already be sorted by date; the relative order of distinct
// dates is preserved. Groups whose chain cannot be reconstructed unambiguously
// (duplicate balances, cycles, or several possible starts) are left untouched.
func ReorderSameDayByBalanceChain(txs []Transaction) []Transaction {
	if len(txs) < 2 {
		return txs
	}
	out := make([]Transaction, 0, len(txs))
	for start := 0; start < len(txs); {
		end := start + 1
		for end < len(txs) && sameChainGroup(txs[start], txs[end]) {
			end++
		}
		if end-start > 1 {
			out = append(out, orderByBalanceChain(txs[start:end])...)
		} else {
			out = append(out, txs[start])
		}
		start = end
	}
	return out
}

// sameChainGroup reports whether a and b belong to the same running-balance
// chain, i.e. the same account on the same effective date.
func sameChainGroup(a, b Transaction) bool {
	return a.AccountUUID == b.AccountUUID &&
		canonicalDate(a.EffectiveDate).Equal(canonicalDate(b.EffectiveDate))
}

// orderByBalanceChain returns group reordered so each transaction's Balance
// follows on from the previous transaction's Balance plus its Amount. If the
// chain is ambiguous or incomplete, group is returned unchanged.
func orderByBalanceChain(group []Transaction) []Transaction {
	n := len(group)
	if n < 2 {
		return group
	}

	// Balance-after values must be unique for the chain to be unambiguous.
	after := make(map[int64]int, n)
	for i := range group {
		c := canonicalCents(group[i].Balance)
		if _, dup := after[c]; dup {
			return group
		}
		after[c] = i
	}

	// Pre-balance (the balance before this transaction) for each transaction.
	pre := make([]int64, n)
	for i := range group {
		pre[i] = canonicalCents(group[i].Balance) - canonicalCents(group[i].Amount)
	}

	// The earliest transaction is the only one whose pre-balance is not the
	// balance-after of another transaction in the group.
	start := -1
	for i := range group {
		if _, ok := after[pre[i]]; !ok {
			if start != -1 {
				return group // more than one candidate start
			}
			start = i
		}
	}
	if start == -1 {
		return group // every pre-balance is a balance-after: ambiguous cycle
	}

	used := make([]bool, n)
	order := make([]Transaction, 0, n)
	cur := start
	for len(order) < n {
		if used[cur] {
			return group
		}
		used[cur] = true
		order = append(order, group[cur])

		next := -1
		for j := range group {
			if !used[j] && pre[j] == canonicalCents(group[cur].Balance) {
				if next != -1 {
					return group // ambiguous successor
				}
				next = j
			}
		}
		if next == -1 {
			break
		}
		cur = next
	}
	if len(order) != n {
		return group
	}
	return order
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
