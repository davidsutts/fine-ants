/*
NAME
  Fine Ants - Finance done properly

AUTHORS
  David Sutton <dsutton1202@gmail.com>

LICENSE
  Copyright (C) 2026 - Echo-dass Software

  This program is free software: you can redistribute it and/or modify
  it under the terms of the GNU General Public License as published by
  the Free Software Foundation, either version 3 of the License, or
  (at your option) any later version.

  This program is distributed in the hope that it will be useful,
  but WITHOUT ANY WARRANTY; without even the implied warranty of
  MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
  GNU General Public License for more details.

  You should have received a copy of the GNU General Public License
  along with this program.  If not, see <https://www.gnu.org/licenses/>.
*/

package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ausocean/cloud/datastore"
	"github.com/davidsutts/fine-ants/accounts"
	"github.com/davidsutts/fine-ants/projects"
	"github.com/davidsutts/fine-ants/stores"
	"github.com/davidsutts/fine-ants/transactions"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/log"
	"github.com/google/uuid"
)

const version = "0.0.1"

// service holds important information about the app accessible by all
// handlers.
type service struct {
	store datastore.Store
	dev   bool
	local bool
}

// registerEndpoints registers the endpoints to be used in the app.
func (svc *service) registerEndpoints(app *fiber.App) {
	api := app.Group("/api")

	api.Get("/version", svc.versionHandler)

	api.Group("/transaction").
		Post("/parse", svc.parseTransactionsHandler).
		Post("/identify", svc.identifyTransactionHandler).
		Post("/hide", svc.hideTransactionHandler).
		Post("/categorise", svc.categoriseTransactionHandler).
		Post("/reclassify", svc.reclassifyTransactionsHandler).
		Post("/assign-project", svc.assignProjectHandler).
		Post("/bulk-assign-project", svc.bulkAssignProjectHandler).
		Get("/get-all", svc.getAllTransactionsHandler).
		Get("/download", svc.downloadTransactionsHandler)
		// Delete("/:id", svc.deleteTransactionHandler)

	api.Group("/project").
		Get("/get-all", svc.getAllProjectsHandler).
		Post("/create", svc.createProjectHandler).
		Post("/update", svc.updateProjectHandler).
		Post("/delete/:id", svc.deleteProjectHandler)

	api.Group("/store").
		Get("/get-all", svc.getAllStoresHandler).
		Get("/groups", svc.getStoreGroupsHandler).
		Post("/create", svc.createStoreHandler).
		Post("/update", svc.updateStoreHandler).
		Post("/delete/:id", svc.deleteStoreHandler).
		Post("/rule/create", svc.createRuleHandler).
		Post("/rule/delete/:id", svc.deleteRuleHandler).
		Post("/suggest", svc.suggestStoreHandler)

	api.Group("/accounts").
		Post("/update", svc.updateAccountHandler).
		Get("/get-all", svc.getAllAccountsHandler).
		Post("/delete/:id", svc.deleteAccountHandler)
}

func errorHandler(c *fiber.Ctx, err error) error {
	log.Errorf("[%s] %v", c.Route().Path, err)
	c.Status(fiber.StatusInternalServerError)
	return nil
}

func main() {
	svc := &service{}

	ctx := context.Background()

	// Get CLI args.
	port := flag.Int("port", 8080, "Port number to host webserver")
	dev := flag.Bool("dev", false, "Run in development mode")
	local := flag.Bool("local", false, "Run with local datastore")
	flag.Parse()

	svc.dev = *dev
	if svc.dev {
		log.Info("running in dev mode")
	}

	svc.local = *local
	if svc.local {
		log.Info("running in local mode")
	}

	svc.getStore(ctx)

	if n, err := transactions.MigrateCategories(ctx, svc.store); err != nil {
		log.Errorf("unable to migrate transaction categories: %v", err)
	} else if n > 0 {
		log.Infof("migrated categories for %d transactions", n)
	}
	if n, err := transactions.HideTransfers(ctx, svc.store); err != nil {
		log.Errorf("unable to hide transfer transactions: %v", err)
	} else if n > 0 {
		log.Infof("hid %d transfer transactions", n)
	}

	app := fiber.New(fiber.Config{ErrorHandler: errorHandler})
	svc.registerEndpoints(app)

	// In local/prod mode serve the built frontend; in dev mode use Vite.
	if !svc.dev {
		app.Static("/", "./webapp/dist")
		app.Get("/*", func(c *fiber.Ctx) error {
			if strings.HasPrefix(c.Path(), "/api") {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not found"})
			}
			return c.SendFile("./webapp/dist/index.html")
		})
	}

	log.Fatal(app.Listen(fmt.Sprintf(":%d", *port)))
}

// versionHandler handles requests to /version.
func (svc *service) versionHandler(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"version": version})
}

func normaliseDescription(desc string) string {
	return strings.Join(strings.Fields(strings.ToLower(desc)), " ")
}

func isInternalTransferTransaction(tx transactions.Transaction) bool {
	if transactions.IsInternalTransfer(tx.Description) {
		return true
	}
	desc := normaliseDescription(tx.Description)
	if strings.Contains(desc, "ib tfr") {
		log.Infof("unmatched IB TFR transaction: %q", tx.Description)
	}
	return false
}

func (svc *service) parseTransactionsHandler(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return fmt.Errorf("unable to get formfile: %v", err)
	}

	account := c.FormValue("account")
	if uuid.Validate(account) != nil {
		return fmt.Errorf("invalid account UUID provided")
	}

	file, err := fh.Open()
	if err != nil {
		return fmt.Errorf("unable to open formfile: %v", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": fmt.Sprintf("unable to read all transactions: %v", err)})
	}

	txs, err := transactions.ParseTransactionsFromCSV(data)
	if err != nil {
		log.Errorf("unable to parse transactions from CSV: %v", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": fmt.Sprintf("unable to parse transactions: %v", err)})
	}

	// Internal transfers are identified for reporting, not discarded here.
	for i := range txs {
		txs[i].AccountUUID = account
	}

	existing, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return fmt.Errorf("unable to get existing transactions: %v", err)
	}

	rules, err := stores.GetAllRules(c.Context(), svc.store)
	if err != nil {
		return err
	}

	for _, tx := range transactions.FilterNew(existing, txs) {
		tx.StoreID = stores.ResolveStoreID(tx.Description, tx.AccountUUID, rules)
		if !transactions.ApplyCategoryRules(&tx) {
			if err := tx.TryClassify(); err != nil {
				log.Errorf("failed to classify transaction: %v", err)
			}
		}
		if tx.Category == "Transfer" {
			tx.Hidden = true
		}

		err := tx.Create(c.Context(), svc.store)
		if err != nil && err != datastore.ErrEntityExists {
			log.Errorf("unable to create transaction (%s): %v", tx.Description, err)
		}
	}

	return c.JSON(nil)

}

func (svc *service) getAllTransactionsHandler(c *fiber.Ctx) error {
	txs, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}

	for i := range txs {
		txs[i].InternalTransfer = transactions.IsInternalTransfer(txs[i].Description)
	}

	slices.SortStableFunc(txs, func(a, b transactions.Transaction) int {
		if dateOrder := a.EffectiveDate.Compare(b.EffectiveDate); dateOrder != 0 {
			return dateOrder
		}

		if enteredOrder := a.EnteredDate.Compare(b.EnteredDate); enteredOrder != 0 {
			return enteredOrder
		}
		return strings.Compare(a.ID, b.ID)
	})

	// Within each day, order transactions so their balances form a sensible
	// running chain (this is what the statement's Balance column encodes).
	txs = transactions.ReorderSameDayByBalanceChain(txs)

	return c.JSON(txs)
}

func (svc *service) categoriseTransactionHandler(c *fiber.Ctx) error {
	tx := transactions.Transaction{}
	err := json.Unmarshal(c.Body(), &tx)
	if err != nil {
		return fmt.Errorf("unable to unmarshal transaction from body: %v", err)
	}

	ctx := c.UserContext()
	updated, err := tx.UpdateCategoryWithResult(ctx, svc.store, tx.Category)
	if err != nil {
		return fmt.Errorf("unable to update transaction category: %v", err)
	}

	next, err := updated.GetNextUncategorised(ctx, svc.store)
	if err != nil {
		return fmt.Errorf("unable to get next transaction: %v", err)
	}

	log.Infof("Categorised transaction: %+v", updated)

	out := []transactions.Transaction{*updated}
	if next != nil {
		out = append(out, *next)
	}
	return c.JSON(out)
}

func (svc *service) reclassifyTransactionsHandler(c *fiber.Ctx) error {
	result, err := transactions.ReclassifyTransactions(c.Context(), svc.store)
	if err != nil {
		return fmt.Errorf("unable to reclassify transactions: %w", err)
	}
	return c.JSON(result)
}

// func (svc *service) deleteTransactionHandler(c *fiber.Ctx) error {
// 	id := c.quer
// }

func (svc *service) hideTransactionHandler(c *fiber.Ctx) error {
	var req struct {
		ID     string `json:"ID"`
		Hidden bool   `json:"hidden"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return err
	}
	if req.ID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "transaction ID is required"})
	}

	all, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}
	var target *transactions.Transaction
	for i := range all {
		if all[i].ID == req.ID {
			target = &all[i]
			break
		}
	}
	if target == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "transaction not found"})
	}
	if err := target.UpdateHidden(c.Context(), svc.store, req.Hidden); err != nil {
		return err
	}
	return c.JSON(target)
}

func (svc *service) downloadTransactionsHandler(c *fiber.Ctx) error {
	txs, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}

	storeNames := map[string]string{}
	allStores, err := stores.GetAllStores(c.Context(), svc.store)
	if err != nil {
		return err
	}
	for _, s := range allStores {
		storeNames[s.ID] = s.Name
	}

	w := csv.NewWriter(c)
	defer w.Flush()
	if err := w.Write([]string{"Date", "Store", "Description", "Amount", "Category", "CategorySource"}); err != nil {
		return err
	}
	for _, tx := range txs {
		err = w.Write([]string{tx.EffectiveDate.String(), storeNames[tx.StoreID], tx.Description, strconv.FormatFloat(tx.Amount, 'f', 2, 64), tx.Category, tx.CategorySource})
		if err != nil {
			log.Errorf("failed to write record")
		}
	}

	c.Response().Header.SetContentType("text/csv")
	c.Response().Header.Set("Content-Disposition", "attachment; filename=transactions.csv")

	return nil
}

func (svc *service) updateAccountHandler(c *fiber.Ctx) error {
	accs := []accounts.Account{}
	err := json.Unmarshal(c.Body(), &accs)
	if err != nil {
		return fmt.Errorf("unable to parse body: %v", err)
	}

	log.Infof("accounts: %+v", accs)

	ctx := c.Context()
	for _, acc := range accs {
		var err error
		if acc.UUID == "" {
			err = accounts.CreateAccount(ctx, svc.store, acc.Name)
		} else {
			err = accounts.UpdateAccount(ctx, svc.store, acc.UUID, acc.Name)
		}
		if err != nil {
			return fmt.Errorf("failed to update/create account: %v", err)
		}
	}

	return svc.getAllAccountsHandler(c)
}

func (svc *service) getAllAccountsHandler(c *fiber.Ctx) error {
	accs, err := accounts.GetAllAccounts(c.Context(), svc.store)
	if err != nil {
		return fmt.Errorf("failed getting all transactions: %v", err)
	}

	return c.JSON(accs)
}

func (svc *service) deleteAccountHandler(c *fiber.Ctx) error {
	id := c.Params("id")
	if id == "" {
		return fmt.Errorf("no id given")
	}

	ctx := c.Context()
	err := transactions.DeleteAllTransactionsByAccount(ctx, svc.store, id)
	if err != nil {
		return fmt.Errorf("unable to delete all transactions for account: %v", err)
	}
	if err := accounts.DeleteAccount(ctx, svc.store, id); err != nil {
		return fmt.Errorf("unable to delete account: %v", err)
	}

	return svc.getAllAccountsHandler(c)
}

type storeData struct {
	Stores []stores.Store `json:"Stores"`
	Rules  []stores.Rule  `json:"Rules"`
}

func (svc *service) getAllStoresHandler(c *fiber.Ctx) error {
	st, err := stores.GetAllStores(c.Context(), svc.store)
	if err != nil {
		return err
	}
	rules, err := stores.GetAllRules(c.Context(), svc.store)
	if err != nil {
		return err
	}
	return c.JSON(storeData{Stores: st, Rules: rules})
}

func (svc *service) createStoreHandler(c *fiber.Ctx) error {
	var req struct {
		Name            string `json:"name"`
		DefaultCategory string `json:"defaultCategory"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return err
	}
	s, err := stores.CreateStore(c.Context(), svc.store, req.Name, req.DefaultCategory)
	if err != nil {
		return err
	}
	return c.JSON(s)
}

func (svc *service) updateStoreHandler(c *fiber.Ctx) error {
	var s stores.Store
	if err := json.Unmarshal(c.Body(), &s); err != nil {
		return err
	}
	if err := stores.UpdateStore(c.Context(), svc.store, s.ID, s.Name, s.DefaultCategory); err != nil {
		return err
	}
	return c.JSON(s)
}

func (svc *service) deleteStoreHandler(c *fiber.Ctx) error {
	return stores.DeleteStore(c.Context(), svc.store, c.Params("id"))
}

func (svc *service) createRuleHandler(c *fiber.Ctx) error {
	var r stores.Rule
	if err := json.Unmarshal(c.Body(), &r); err != nil {
		return err
	}
	created, err := stores.CreateRule(c.Context(), svc.store, r)
	if err != nil {
		return err
	}
	return c.JSON(created)
}

func (svc *service) deleteRuleHandler(c *fiber.Ctx) error {
	return stores.DeleteRule(c.Context(), svc.store, c.Params("id"))
}

func (svc *service) identifyTransactionHandler(c *fiber.Ctx) error {
	var req struct {
		ID              string `json:"ID"`
		TransactionID   string `json:"transactionID"`
		StoreID         string `json:"storeID"`
		NewStoreName    string `json:"newStoreName"`
		DefaultCategory string `json:"defaultCategory"`
		CreateRule      bool   `json:"createRule"`
		ApplyToMatching bool   `json:"applyToMatching"`
		DescriptorKey   string `json:"descriptorKey"`
		Exact           bool   `json:"exact"`
		CardLast4       string `json:"cardLast4"`
		AccountUUID     string `json:"accountUUID"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return err
	}
	id := req.TransactionID
	if id == "" {
		id = req.ID
	}
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "transaction ID is required"})
	}

	all, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}
	var target *transactions.Transaction
	for i := range all {
		if all[i].ID == id {
			target = &all[i]
			break
		}
	}
	if target == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "transaction not found"})
	}

	storeID := req.StoreID
	if strings.TrimSpace(req.NewStoreName) != "" {
		created, err := stores.CreateStore(c.Context(), svc.store, req.NewStoreName, req.DefaultCategory)
		if err != nil {
			return err
		}
		storeID = created.ID
	}
	if storeID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "store ID or new store name is required"})
	}
	allStores, err := stores.GetAllStores(c.Context(), svc.store)
	if err != nil {
		return err
	}
	found := false
	for _, s := range allStores {
		if s.ID == storeID {
			found = true
			break
		}
	}
	if !found {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "unknown store ID"})
	}

	key := req.DescriptorKey
	if key == "" {
		key, _, _, _ = stores.NormaliseDescriptor(target.Description)
	}

	var rule stores.Rule
	if req.CreateRule && key != "" {
		rule, err = stores.CreateRule(c.Context(), svc.store, stores.Rule{
			StoreID:       storeID,
			DescriptorKey: key,
			Exact:         req.Exact,
			CardLast4:     req.CardLast4,
			AccountUUID:   req.AccountUUID,
		})
		if err != nil {
			return err
		}
	}

	affected := []transactions.Transaction{*target}
	if key != "" && (rule.ID != "" || req.ApplyToMatching) {
		for i := range all {
			if all[i].ID == id || all[i].StoreID != "" {
				continue
			}
			if rule.ID != "" {
				if stores.MatchRule(rule, all[i].Description, all[i].AccountUUID) {
					affected = append(affected, all[i])
				}
			} else {
				key, card, _, _ := stores.NormaliseDescriptor(all[i].Description)
				tkey, _, _, _ := stores.NormaliseDescriptor(target.Description)
				if key == tkey && (req.CardLast4 == "" || req.CardLast4 == card) && (req.AccountUUID == "" || req.AccountUUID == all[i].AccountUUID) {
					affected = append(affected, all[i])
				}
			}
		}
	}

	for i := range affected {
		if err := affected[i].UpdateStoreID(c.Context(), svc.store, storeID); err != nil {
			return err
		}
	}
	return c.JSON(fiber.Map{"updated": affected, "store": storeID, "rule": rule})
}

func (svc *service) suggestStoreHandler(c *fiber.Ctx) error {
	var tx transactions.Transaction
	if err := json.Unmarshal(c.Body(), &tx); err != nil {
		return err
	}
	all, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}
	rules, err := stores.GetAllRules(c.Context(), svc.store)
	if err != nil {
		return err
	}
	allStores, err := stores.GetAllStores(c.Context(), svc.store)
	if err != nil {
		return err
	}
	byID := make(map[string]stores.Store, len(allStores))
	for _, s := range allStores {
		byID[s.ID] = s
	}
	prior := make([]stores.PriorTransaction, 0, len(all))
	for _, t := range all {
		if t.StoreID != "" {
			prior = append(prior, stores.PriorTransaction{Description: t.Description, AccountUUID: t.AccountUUID, Amount: t.Amount, StoreID: t.StoreID})
		}
	}
	return c.JSON(stores.Suggest(tx.Description, tx.AccountUUID, rules, byID, prior))
}

type storeGroup struct {
	DescriptorKey string                     `json:"DescriptorKey"`
	CardLast4     string                     `json:"CardLast4"`
	AccountUUID   string                     `json:"AccountUUID"`
	Channel       string                     `json:"Channel"`
	Generic       bool                       `json:"Generic"`
	Count         int                        `json:"Count"`
	Total         float64                    `json:"Total"`
	Samples       []transactions.Transaction `json:"Samples"`
}

type storeGroupKey struct {
	descriptorKey string
	cardLast4     string
	accountUUID   string
	channel       string
	generic       bool
}

// Project handlers

func (svc *service) getAllProjectsHandler(c *fiber.Ctx) error {
	projs, err := projects.GetAllProjects(c.Context(), svc.store)
	if err != nil {
		return err
	}
	return c.JSON(projs)
}

func (svc *service) createProjectHandler(c *fiber.Ctx) error {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Category    string `json:"category"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return err
	}
	p, err := projects.CreateProject(c.Context(), svc.store, req.Name, req.Description, req.Category)
	if err != nil {
		return err
	}
	return c.JSON(p)
}

func (svc *service) updateProjectHandler(c *fiber.Ctx) error {
	var req struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Category    string `json:"category"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return err
	}
	if req.ID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "project ID is required"})
	}
	if err := projects.UpdateProject(c.Context(), svc.store, req.ID, req.Name, req.Description, req.Category); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true})
}

func (svc *service) deleteProjectHandler(c *fiber.Ctx) error {
	id := c.Params("id")
	if id == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "project ID is required"})
	}

	// First, unassign all transactions from this project
	all, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}
	for i := range all {
		if all[i].ProjectID == id {
			if err := all[i].UpdateProjectID(c.Context(), svc.store, ""); err != nil {
				return err
			}
		}
	}

	if err := projects.DeleteProject(c.Context(), svc.store, id); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"success": true})
}

func (svc *service) assignProjectHandler(c *fiber.Ctx) error {
	var req struct {
		TransactionID string `json:"transactionID"`
		ProjectID     string `json:"projectID"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return err
	}
	if req.TransactionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "transaction ID is required"})
	}

	all, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}
	var target *transactions.Transaction
	for i := range all {
		if all[i].ID == req.TransactionID {
			target = &all[i]
			break
		}
	}
	if target == nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "transaction not found"})
	}

	if err := target.UpdateProjectID(c.Context(), svc.store, req.ProjectID); err != nil {
		return err
	}
	return c.JSON(target)
}

func (svc *service) bulkAssignProjectHandler(c *fiber.Ctx) error {
	var req struct {
		TransactionIDs []string `json:"transactionIDs"`
		ProjectID      string   `json:"projectID"`
	}
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return err
	}
	if len(req.TransactionIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "transaction IDs are required"})
	}

	all, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}

	idMap := make(map[string]bool)
	for _, id := range req.TransactionIDs {
		idMap[id] = true
	}

	updated := []transactions.Transaction{}
	for i := range all {
		if idMap[all[i].ID] {
			if err := all[i].UpdateProjectID(c.Context(), svc.store, req.ProjectID); err != nil {
				return err
			}
			updated = append(updated, all[i])
		}
	}
	return c.JSON(fiber.Map{"updated": updated, "count": len(updated)})
}

func (svc *service) getStoreGroupsHandler(c *fiber.Ctx) error {
	all, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}
	rules, err := stores.GetAllRules(c.Context(), svc.store)
	if err != nil {
		return err
	}
	grouped := map[storeGroupKey]*storeGroup{}
	for _, tx := range all {
		if tx.Hidden || tx.StoreID != "" || stores.ResolveStoreID(tx.Description, tx.AccountUUID, rules) != "" {
			continue
		}
		key, card, channel, generic := stores.NormaliseDescriptor(tx.Description)
		gk := storeGroupKey{key, card, tx.AccountUUID, channel, generic}
		g, ok := grouped[gk]
		if !ok {
			g = &storeGroup{
				DescriptorKey: key,
				CardLast4:     card,
				AccountUUID:   tx.AccountUUID,
				Channel:       channel,
				Generic:       generic,
				Samples:       []transactions.Transaction{},
			}
			grouped[gk] = g
		}
		g.Count++
		g.Total += tx.Amount
		if len(g.Samples) < 5 {
			g.Samples = append(g.Samples, tx)
		}
	}
	out := make([]storeGroup, 0, len(grouped))
	for _, g := range grouped {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].DescriptorKey < out[j].DescriptorKey
	})
	return c.JSON(out)
}
