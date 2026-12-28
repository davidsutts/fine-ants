package stores

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/ausocean/cloud/datastore"
	"github.com/google/uuid"
)

const (
	TypeStore = "Store"
	TypeRule  = "StoreRule"
)

type Store struct {
	ID              string
	Name            string
	DefaultCategory string
}

func (s *Store) Copy(datastore.Entity) (datastore.Entity, error) {
	return nil, datastore.ErrUnimplemented
}
func (s *Store) GetCache() datastore.Cache { return nil }

type Rule struct {
	ID            string
	StoreID       string
	DescriptorKey string
	Exact         bool
	CardLast4     string
	AccountUUID   string
}

func (r *Rule) Copy(datastore.Entity) (datastore.Entity, error) {
	return nil, datastore.ErrUnimplemented
}
func (r *Rule) GetCache() datastore.Cache { return nil }

func CreateStore(ctx context.Context, store datastore.Store, name, defaultCategory string) (Store, error) {
	s := Store{ID: uuid.NewString(), Name: strings.TrimSpace(name), DefaultCategory: defaultCategory}
	if s.Name == "" {
		return Store{}, fmt.Errorf("store name is required")
	}
	if err := store.Create(ctx, store.NameKey(TypeStore, s.ID), &s); err != nil {
		return Store{}, err
	}
	return s, nil
}

func UpdateStore(ctx context.Context, st datastore.Store, id, name, defaultCategory string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("store name is required")
	}
	dst := &Store{}
	return st.Update(ctx, st.NameKey(TypeStore, id), func(e datastore.Entity) {
		s, ok := e.(*Store)
		if !ok {
			return
		}
		s.Name = name
		s.DefaultCategory = defaultCategory
	}, dst)
}

func DeleteStore(ctx context.Context, st datastore.Store, id string) error {
	if err := st.Delete(ctx, st.NameKey(TypeStore, id)); err != nil {
		return err
	}
	rules, err := GetAllRules(ctx, st)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if r.StoreID != id {
			continue
		}
		if err := st.Delete(ctx, st.NameKey(TypeRule, r.ID)); err != nil {
			return err
		}
	}
	return nil
}

func CreateRule(ctx context.Context, st datastore.Store, r Rule) (Rule, error) {
	if r.StoreID == "" {
		return Rule{}, fmt.Errorf("store id is required")
	}
	if r.DescriptorKey == "" {
		return Rule{}, fmt.Errorf("descriptor key is required")
	}
	r.ID = uuid.NewString()
	if err := st.Create(ctx, st.NameKey(TypeRule, r.ID), &r); err != nil {
		return Rule{}, err
	}
	return r, nil
}

func DeleteRule(ctx context.Context, st datastore.Store, id string) error {
	return st.Delete(ctx, st.NameKey(TypeRule, id))
}

func GetAllStores(ctx context.Context, st datastore.Store) ([]Store, error) {
	out := []Store{}
	q := st.NewQuery(TypeStore, false, "ID")
	_, err := st.GetAll(ctx, q, &out)
	if err != nil {
		return nil, fmt.Errorf("unable to get all stores: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func GetAllRules(ctx context.Context, st datastore.Store) ([]Rule, error) {
	out := []Rule{}
	q := st.NewQuery(TypeRule, false, "ID")
	_, err := st.GetAll(ctx, q, &out)
	if err != nil {
		return nil, fmt.Errorf("unable to get all store rules: %w", err)
	}
	return out, nil
}

var (
	prefixes = []string{
		"VISA CREDIT/REFUND", "VISA PURCHASE", "EFTPOS PURCHASE", "EFTPOS CASH WITHDRAWAL", "EFTPOS CREDIT",
		"OSKO DIRECT CREDIT", "OSKO TFR", "OSKO DIRECT", "IB TFR", "BPAY PAYMENT", "DIRECT DEBIT", "DIRECT CREDIT",
		"PAYROLL CREDIT", "LOAN REPAYMENT", "SETTLEMENT FUNDS",
	}
	cardTrailing = regexp.MustCompile(`\s+(?P<card>\d{4})$`)
	digits       = regexp.MustCompile(`\b\d{4,}\b`)
	spaceRe      = regexp.MustCompile(`\s+`)
)

func NormaliseDescriptor(desc string) (key string, cardLast4 string, channel string, generic bool) {
	s := spaceRe.ReplaceAllString(strings.TrimSpace(desc), " ")
	upper := strings.ToUpper(s)

	for _, p := range prefixes {
		if strings.HasPrefix(upper, p) {
			channel = p
			s = strings.TrimSpace(s[len(p):])
			upper = strings.ToUpper(s)
			break
		}
	}

	if m := cardTrailing.FindStringSubmatch(upper); len(m) > 0 {
		cardLast4 = m[1]
		s = strings.TrimSpace(cardTrailing.ReplaceAllString(s, ""))
		upper = strings.ToUpper(s)
	}

	// keep reference-like context for transfers/payments, but drop long numeric refs for card merchants
	key = upper
	if !isTransferChannel(channel) {
		key = digits.ReplaceAllString(key, "")
		key = spaceRe.ReplaceAllString(strings.TrimSpace(key), " ")
	} else {
		key = spaceRe.ReplaceAllString(strings.TrimSpace(key), " ")
	}

	lk := strings.TrimSpace(key)
	generic = lk == "" || lk == "PAYPAL" || strings.HasPrefix(lk, "PAYPAL ") ||
		strings.HasPrefix(lk, "SQ *") || strings.HasPrefix(lk, "EBAY O*") ||
		strings.HasPrefix(lk, "GOOGLE ") || strings.HasPrefix(lk, "AMAZON") ||
		lk == "VISA PURCHASE" || lk == "EFTPOS PURCHASE" || lk == "DIRECT DEBIT" || lk == "DIRECT CREDIT"
	return key, cardLast4, channel, generic
}

func isTransferChannel(channel string) bool {
	switch channel {
	case "OSKO DIRECT CREDIT", "OSKO TFR", "OSKO DIRECT", "IB TFR", "BPAY PAYMENT", "DIRECT DEBIT", "DIRECT CREDIT", "PAYROLL CREDIT", "LOAN REPAYMENT", "SETTLEMENT FUNDS":
		return true
	default:
		return false
	}
}

func DescriptorKey(desc string) string {
	k, _, _, _ := NormaliseDescriptor(desc)
	return k
}

func MatchRule(r Rule, desc, accountUUID string) bool {
	key, card, _, _ := NormaliseDescriptor(desc)
	if r.AccountUUID != "" && r.AccountUUID != accountUUID {
		return false
	}
	if r.CardLast4 != "" && r.CardLast4 != card {
		return false
	}
	if r.Exact {
		return key == strings.ToUpper(strings.TrimSpace(r.DescriptorKey))
	}
	ruleKey := strings.ToUpper(strings.TrimSpace(r.DescriptorKey))
	return key == ruleKey || strings.HasPrefix(key, ruleKey) || strings.HasPrefix(ruleKey, key)
}

func ResolveStoreID(desc, accountUUID string, rules []Rule) string {
	best := ""
	bestScore := -1
	key, card, _, _ := NormaliseDescriptor(desc)
	for _, r := range rules {
		if !MatchRule(r, desc, accountUUID) {
			continue
		}
		score := 0
		ruleKey := strings.ToUpper(strings.TrimSpace(r.DescriptorKey))
		if r.Exact && key == ruleKey {
			score += 100
		} else if key == ruleKey {
			score += 80
		} else {
			score += 40
		}
		if r.CardLast4 != "" && r.CardLast4 == card {
			score += 20
		}
		if r.AccountUUID != "" && r.AccountUUID == accountUUID {
			score += 20
		}
		if score > bestScore {
			bestScore = score
			best = r.StoreID
		}
	}
	return best
}

type Suggestion struct {
	StoreID    string  `json:"StoreID"`
	StoreName  string  `json:"StoreName"`
	Score      int     `json:"Score"`
	Reason     string  `json:"Reason"`
	Confidence float64 `json:"Confidence"`
}

type PriorTransaction struct {
	Description string
	AccountUUID string
	Amount      float64
	StoreID     string
}

// Suggest stores for a transaction based on existing rules and historical mappings.
// prior is a list of previously identified transactions (storeID must be set).
func Suggest(desc, accountUUID string, rules []Rule, storesByID map[string]Store, prior []PriorTransaction) []Suggestion {
	key, _, _, generic := NormaliseDescriptor(desc)
	scores := map[string]int{}
	reasons := map[string]string{}
	add := func(storeID string, points int, reason string) {
		if storeID == "" {
			return
		}
		scores[storeID] += points
		if reasons[storeID] == "" || points >= 40 {
			reasons[storeID] = reason
		}
	}

	resolved := ResolveStoreID(desc, accountUUID, rules)
	if resolved != "" {
		add(resolved, 100, "Matches an existing store rule")
	}

	for _, p := range prior {
		if p.StoreID == "" {
			continue
		}
		pk, _, _, _ := NormaliseDescriptor(p.Description)
		if pk == key && key != "" && !generic {
			add(p.StoreID, 50, fmt.Sprintf("Previously identified for \"%s\"", key))
		} else if pk == key && key != "" && generic {
			add(p.StoreID, 10, fmt.Sprintf("Same descriptor key (%s)", key))
		}
		if p.AccountUUID == accountUUID && pk == key && key != "" {
			add(p.StoreID, 10, "Same account/card and descriptor")
		}
	}

	out := []Suggestion{}
	for id, score := range scores {
		s := Suggestion{StoreID: id, Score: score, Reason: reasons[id]}
		if st, ok := storesByID[id]; ok {
			s.StoreName = st.Name
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].StoreName < out[j].StoreName
	})
	if len(out) > 5 {
		out = out[:5]
	}
	max := 1
	if len(out) > 0 {
		max = out[0].Score
	}
	for i := range out {
		out[i].Confidence = float64(out[i].Score) / float64(max)
	}
	return out
}
