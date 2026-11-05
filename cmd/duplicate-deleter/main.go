package main

import (
	"context"
	"time"

	"github.com/ausocean/cloud/datastore"
	"github.com/davidsutts/fine-ants/accounts"
	"github.com/davidsutts/fine-ants/transactions"
	"github.com/gofiber/fiber/v2/log"
)

// service holds important information about the app accessible by all
// handlers.
type service struct {
	store datastore.Store
	dev   bool
	local bool
}

func registerEntities(store datastore.Store) {
	datastore.RegisterEntity(transactions.TypeTransaction, func() datastore.Entity { return &transactions.Transaction{} })
	datastore.RegisterEntity(accounts.TypeAccount, func() datastore.Entity { return &accounts.Account{} })
}

func (svc *service) getStore(ctx context.Context) {
	kind := "cloud"
	id := "fine-ants"
	if svc.local {
		kind = "file"
	}
	if svc.dev {
		kind = "file"
		id = "fine-ants.dev"
	}
	var err error
	svc.store, err = datastore.NewStore(ctx, kind, id, "")
	if err != nil {
		log.Fatalf("unable to get store: %v", err)
	}

	registerEntities(svc.store)

	log.Infof("created new %sstore", kind)
}

func main() {
	ctx := context.Background()
	svc := &service{local: true}

	// Get Datastore.
	svc.getStore(ctx)

	// Get all transactions.
	txs, err := transactions.GetAll(ctx, svc.store)
	if err != nil {
		log.Fatal(err)
	}

	for i, txComp := range txs {
		hasMatches := false
		matches := []transactions.Transaction{}
		for _, txSearch := range txs[i:] {
			if txSearch.Amount == txComp.Amount && txSearch.EffectiveDate == txComp.EffectiveDate {
				hasMatches = true
				matches = append(matches, txSearch)
			}
		}

		if !hasMatches {
			continue
		}

		log.Infof("Transation: %s \t(%s|%f) has matches", txComp.Description, txComp.EffectiveDate.Format(time.DateOnly), txComp.Amount)
	}
}
