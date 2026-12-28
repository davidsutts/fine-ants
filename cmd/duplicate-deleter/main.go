package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"github.com/davidsutts/fine-ants/stores"
	"log"
	"os"
	"sort"
	"time"

	"github.com/ausocean/cloud/datastore"
	"github.com/davidsutts/fine-ants/accounts"
	"github.com/davidsutts/fine-ants/transactions"
)

func registerEntities(store datastore.Store) {
	datastore.RegisterEntity(stores.TypeStore, func() datastore.Entity { return &stores.Store{} })
	datastore.RegisterEntity(stores.TypeRule, func() datastore.Entity { return &stores.Rule{} })
	datastore.RegisterEntity(transactions.TypeTransaction, func() datastore.Entity { return &transactions.Transaction{} })
	datastore.RegisterEntity(accounts.TypeAccount, func() datastore.Entity { return &accounts.Account{} })
}

func getStore(ctx context.Context, local, dev bool) datastore.Store {
	kind := "cloud"
	id := "fine-ants"
	if local {
		kind = "file"
	}
	if dev {
		kind = "file"
		id = "fine-ants.dev"
	}

	store, err := datastore.NewStore(ctx, kind, id, "")
	if err != nil {
		log.Fatalf("unable to get store: %v", err)
	}

	registerEntities(store)

	return store
}

// pickSurvivor returns the detailed (longest description) transaction, breaking
// ties by earliest entered date and then ID.
func pickSurvivor(txs []transactions.Transaction) (transactions.Transaction, []transactions.Transaction) {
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

func chooseCategory(survivor transactions.Transaction, others []transactions.Transaction) string {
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

func writeConflict(w *csv.Writer, key transactions.NaturalKey, survivor transactions.Transaction, chosen string, others []transactions.Transaction) {
	if w == nil {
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

	other := others[0]
	w.Write([]string{
		key.EffectiveDate.Format(time.DateOnly),
		key.AccountUUID,
		fmt.Sprintf("%.2f", key.Amount),
		fmt.Sprintf("%.2f", key.Balance),
		survivor.Description,
		chosen,
		other.Description,
		other.Category,
	})
}

func main() {
	local := flag.Bool("local", false, "use local file store")
	dev := flag.Bool("dev", false, "use development file store")
	apply := flag.Bool("apply", false, "delete duplicates (default is a dry run)")
	reportPath := flag.String("report", "conflicts.csv", "path for the category conflict report")
	flag.Parse()

	ctx := context.Background()
	store := getStore(ctx, *local, *dev)

	txs, err := transactions.GetAll(ctx, store)
	if err != nil {
		log.Fatal(err)
	}

	groups := make(map[transactions.NaturalKey][]transactions.Transaction)
	for _, tx := range txs {
		key := tx.NaturalKey()
		groups[key] = append(groups[key], tx)
	}
	fmt.Printf("loaded %d transactions in %d groups\n", len(txs), len(groups))

	keys := make([]transactions.NaturalKey, 0, len(groups))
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

	var report *csv.Writer
	if *reportPath != "" {
		f, err := os.Create(*reportPath)
		if err != nil {
			log.Fatalf("unable to create report: %v", err)
		}
		defer f.Close()
		report = csv.NewWriter(f)
		defer report.Flush()
		report.Write([]string{
			"EffectiveDate", "AccountUUID", "Amount", "Balance",
			"KeptDescription", "KeptCategory", "DuplicateDescription", "DuplicateCategory",
		})
	}

	var groupCount, deleteCount int
	for _, key := range keys {
		survivor, others := pickSurvivor(groups[key])
		chosen := chooseCategory(survivor, others)
		writeConflict(report, key, survivor, chosen, others)

		groupCount++
		deleteCount += len(others)
		fmt.Printf("%s %s amount=%.2f balance=%.2f keep=%q delete=%d\n",
			key.EffectiveDate.Format(time.DateOnly), key.AccountUUID, key.Amount, key.Balance, survivor.Description, len(others))

		if !*apply {
			continue
		}

		if chosen != survivor.Category {
			survivor.Category = chosen
			if err := survivor.UpdateCategory(ctx, store, chosen); err != nil {
				log.Printf("failed to update category for %s: %v", survivor.ID, err)
			}
		}
		for _, o := range others {
			if err := store.Delete(ctx, store.NameKey(transactions.TypeTransaction, o.ID)); err != nil {
				log.Printf("failed to delete %s: %v", o.ID, err)
			}
		}
	}

	mode := "dry run"
	if *apply {
		mode = "applied"
	}
	fmt.Printf("%s: %d duplicate groups, %d records deleted\n", mode, groupCount, deleteCount)
}
