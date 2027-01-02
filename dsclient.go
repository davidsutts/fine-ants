package main

import (
	"context"
	"github.com/davidsutts/fine-ants/projects"
	"github.com/davidsutts/fine-ants/stores"

	"github.com/ausocean/cloud/datastore"
	"github.com/davidsutts/fine-ants/accounts"
	"github.com/davidsutts/fine-ants/transactions"
	"github.com/gofiber/fiber/v2/log"
)

func registerEntities(store datastore.Store) {
	datastore.RegisterEntity(stores.TypeStore, func() datastore.Entity { return &stores.Store{} })
	datastore.RegisterEntity(stores.TypeRule, func() datastore.Entity { return &stores.Rule{} })
	datastore.RegisterEntity(transactions.TypeTransaction, func() datastore.Entity { return &transactions.Transaction{} })
	datastore.RegisterEntity(accounts.TypeAccount, func() datastore.Entity { return &accounts.Account{} })
	datastore.RegisterEntity(projects.TypeProject, func() datastore.Entity { return &projects.Project{} })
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
