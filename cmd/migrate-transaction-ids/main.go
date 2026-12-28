package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/davidsutts/fine-ants/stores"
	"log"
	"os"
	"time"

	"github.com/ausocean/cloud/datastore"
	"github.com/davidsutts/fine-ants/accounts"
	"github.com/davidsutts/fine-ants/transactions"
)

func registerEntities() {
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

	registerEntities()

	return store
}

func backup(ctx context.Context, store datastore.Store, path string) error {
	txs, err := transactions.GetAll(ctx, store)
	if err != nil {
		return fmt.Errorf("unable to get transactions for backup: %w", err)
	}
	data, err := json.MarshalIndent(txs, "", "  ")
	if err != nil {
		return fmt.Errorf("unable to encode backup: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("unable to write backup: %w", err)
	}
	return nil
}

func main() {
	local := flag.Bool("local", false, "use local file store")
	dev := flag.Bool("dev", false, "use development file store")
	apply := flag.Bool("apply", false, "delete duplicates and re-key transactions (default is a dry run)")
	reportPath := flag.String("report", "conflicts.csv", "path for the category conflict report (empty disables)")
	backupPath := flag.String("backup", "transactions.pre-migration.json", "path for a JSON backup taken before applying (empty disables)")
	flag.Parse()

	ctx := context.Background()
	store := getStore(ctx, *local, *dev)

	if *apply && *backupPath != "" {
		if err := backup(ctx, store, *backupPath); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote backup to %s", *backupPath)
	}

	var report *csv.Writer
	if *reportPath != "" {
		f, err := os.Create(*reportPath)
		if err != nil {
			log.Fatalf("unable to create report: %v", err)
		}
		defer f.Close()
		report = csv.NewWriter(f)
		defer report.Flush()
		if err := report.Write([]string{
			"EffectiveDate", "AccountUUID", "Amount", "Balance",
			"KeptDescription", "KeptCategory", "DuplicateDescription", "DuplicateCategory",
		}); err != nil {
			log.Fatalf("unable to write report header: %v", err)
		}
	}

	opts := transactions.MigrationOptions{
		Apply: *apply,
		Log:   func(format string, args ...any) { fmt.Printf(format+"\n", args...) },
	}
	if report != nil {
		opts.OnConflict = func(c transactions.Conflict) {
			if err := report.Write([]string{
				c.Key.EffectiveDate.Format(time.DateOnly),
				c.Key.AccountUUID,
				fmt.Sprintf("%.2f", c.Key.Amount),
				fmt.Sprintf("%.2f", c.Key.Balance),
				c.Survivor.Description,
				c.ChosenCategory,
				c.Duplicate.Description,
				c.Duplicate.Category,
			}); err != nil {
				log.Printf("unable to write conflict: %v", err)
			}
		}
	}

	res, err := transactions.MigrateTransactionIDs(ctx, store, opts)
	if err != nil {
		log.Fatal(err)
	}

	mode := "dry run"
	if *apply {
		mode = "applied"
	}
	fmt.Printf("%s: %d transactions in %d groups, %d duplicate groups, %d duplicates deleted, %d rekeyed, %d remaining duplicates, %d non-canonical IDs\n",
		mode, res.Total, res.Groups, res.DuplicateGroups, res.DuplicatesDeleted, res.Rekeyed, res.RemainingDuplicates, res.NonCanonicalIDs)
}
