package transactions

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/ausocean/cloud/datastore"
)

type Conflict struct {
	Key            NaturalKey
	Survivor       Transaction
	ChosenCategory string
	Duplicate      Transaction
}

type MigrationOptions struct {
	Apply      bool
	OnConflict func(Conflict)
	Log        func(format string, args ...any)
}

type MigrationResult struct {
	Total               int
	Groups              int
	DuplicateGroups     int
	DuplicatesDeleted   int
	Rekeyed             int
	RemainingDuplicates int
	NonCanonicalIDs     int
}

func pickSurvivor(txs []Transaction) (Transaction, []Transaction) {
	sort.SliceStable(txs, func(i, j int) bool {
		if len(txs[i].Description) != len(txs[j].Description) {
			return len(txs[i].Description) > len(txs[j].Description)
		}
		if !txs[i].EnteredDate.Equal(txs[j].EnteredDate) {
			return txs[i].EnteredDate.Before(txs[j].EnteredDate)
		}
		return txs[i].ID < txs[j].ID
	})
	return txs[0], txs[1:]
}

func chooseCategory(survivor Transaction, others []Transaction) string {
	if survivor.Category != "" {
		return survivor.Category
	}
	for _, o := range others {
		if o.Category != "" {
			return o.Category
		}
	}
	return ""
}

func categoryMetadata(chooseFrom []Transaction, category string) (string, float64) {
	for _, tx := range chooseFrom {
		if tx.Category == category {
			return tx.CategorySource, tx.CategoryConfidence
		}
	}
	return "", 0
}

func chooseStoreID(survivor Transaction, others []Transaction) string {
	if survivor.StoreID != "" {
		return survivor.StoreID
	}
	for _, o := range others {
		if o.StoreID != "" {
			return o.StoreID
		}
	}
	return ""
}

func reportConflicts(fn func(Conflict), key NaturalKey, survivor Transaction, chosen string, others []Transaction) {
	if fn == nil || len(others) == 0 {
		return
	}
	categories := map[string]struct{}{}
	if chosen != "" {
		categories[chosen] = struct{}{}
	}
	for _, o := range others {
		if o.Category != "" {
			categories[o.Category] = struct{}{}
		}
	}
	if len(categories) <= 1 {
		return
	}
	for _, o := range others {
		fn(Conflict{Key: key, Survivor: survivor, ChosenCategory: chosen, Duplicate: o})
	}
}

func rekey(ctx context.Context, store datastore.Store, tx Transaction, wantID string) error {
	key := store.NameKey(TypeTransaction, wantID)
	var existing Transaction
	err := store.Get(ctx, key, &existing)
	switch {
	case err == nil:
		if existing.Category == "" && tx.Category != "" {
			existing.Category = tx.Category
			if _, err := store.Put(ctx, key, &existing); err != nil {
				return fmt.Errorf("unable to merge category into %s: %w", wantID, err)
			}
		}
	case errors.Is(err, datastore.ErrNoSuchEntity):
		next := tx
		next.ID = wantID
		if _, err := store.Put(ctx, key, &next); err != nil {
			return fmt.Errorf("unable to create canonical transaction %s: %w", wantID, err)
		}
	default:
		return fmt.Errorf("unable to check canonical transaction %s: %w", wantID, err)
	}
	if err := store.Delete(ctx, store.NameKey(TypeTransaction, tx.ID)); err != nil {
		return fmt.Errorf("unable to delete legacy transaction %s: %w", tx.ID, err)
	}
	return nil
}

// MigrateTransactionIDs deduplicates transactions by canonical NaturalKey and
// re-keys survivors to their canonical hash ID. It is safe to re-run.
func MigrateTransactionIDs(ctx context.Context, store datastore.Store, opts MigrationOptions) (MigrationResult, error) {
	txs, err := GetAll(ctx, store)
	if err != nil {
		return MigrationResult{}, fmt.Errorf("unable to get all transactions: %w", err)
	}

	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}

	res := MigrationResult{Total: len(txs)}
	groups := make(map[NaturalKey][]Transaction, len(txs))
	for _, tx := range txs {
		key := tx.NaturalKey()
		groups[key] = append(groups[key], tx)
	}
	res.Groups = len(groups)

	keys := make([]NaturalKey, 0, len(groups))
	for key, group := range groups {
		if len(group) > 1 {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if !a.EffectiveDate.Equal(b.EffectiveDate) {
			return a.EffectiveDate.Before(b.EffectiveDate)
		}
		if a.AccountUUID != b.AccountUUID {
			return a.AccountUUID < b.AccountUUID
		}
		if a.Amount != b.Amount {
			return a.Amount < b.Amount
		}
		return a.Balance < b.Balance
	})

	survivors := make([]Transaction, 0, len(groups))
	for _, key := range keys {
		survivor, others := pickSurvivor(groups[key])
		chosen := chooseCategory(survivor, others)
		chosenSource, chosenConfidence := categoryMetadata(append([]Transaction{survivor}, others...), chosen)
		chosenStore := chooseStoreID(survivor, others)
		reportConflicts(opts.OnConflict, key, survivor, chosen, others)
		res.DuplicateGroups++
		res.DuplicatesDeleted += len(others)
		logf("%s %s amount=%.2f balance=%.2f keep=%q delete=%d",
			key.EffectiveDate.Format(time.DateOnly), key.AccountUUID, key.Amount, key.Balance, survivor.Description, len(others))

		if opts.Apply {
			if chosen != survivor.Category || chosenSource != survivor.CategorySource {
				survivor.Category = chosen
				survivor.CategorySource = chosenSource
				survivor.CategoryConfidence = chosenConfidence
				if err := survivor.UpdateCategoryMetadata(ctx, store, chosen, chosenSource, chosenConfidence); err != nil {
					return res, fmt.Errorf("unable to update category for %s: %w", survivor.ID, err)
				}
			}
			if chosenStore != survivor.StoreID {
				survivor.StoreID = chosenStore
				if err := survivor.UpdateStoreID(ctx, store, chosenStore); err != nil {
					return res, fmt.Errorf("unable to update store for %s: %w", survivor.ID, err)
				}
			}
			for _, o := range others {
				if err := store.Delete(ctx, store.NameKey(TypeTransaction, o.ID)); err != nil {
					return res, fmt.Errorf("unable to delete duplicate %s: %w", o.ID, err)
				}
			}
		}
		survivor.Category = chosen
		survivor.CategorySource = chosenSource
		survivor.CategoryConfidence = chosenConfidence
		survivor.StoreID = chosenStore
		survivors = append(survivors, survivor)
		delete(groups, key)
	}
	for _, group := range groups {
		survivors = append(survivors, group[0])
	}
	sort.Slice(survivors, func(i, j int) bool { return survivors[i].ID < survivors[j].ID })

	for _, tx := range survivors {
		wantID := tx.NaturalKey().Hash()
		if tx.ID == wantID {
			continue
		}
		res.Rekeyed++
		logf("rekey %s -> %s (%q)", tx.ID, wantID, tx.Description)
		if !opts.Apply {
			continue
		}
		if err := rekey(ctx, store, tx, wantID); err != nil {
			return res, err
		}
	}

	if opts.Apply {
		final, err := GetAll(ctx, store)
		if err != nil {
			return res, fmt.Errorf("unable to verify transactions: %w", err)
		}
		seen := make(map[NaturalKey]struct{}, len(final))
		for _, tx := range final {
			key := tx.NaturalKey()
			if _, ok := seen[key]; ok {
				res.RemainingDuplicates++
			}
			seen[key] = struct{}{}
			if tx.ID != key.Hash() {
				res.NonCanonicalIDs++
			}
		}
	}

	return res, nil
}
