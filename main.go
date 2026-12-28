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
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ausocean/cloud/datastore"
	"github.com/davidsutts/fine-ants/accounts"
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
		Post("/categorise", svc.categoriseTransactionHandler).
		Get("/get-all", svc.getAllTransactionsHandler).
		Get("/download", svc.downloadTransactionsHandler)
		// Delete("/:id", svc.deleteTransactionHandler)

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

func normaliseDescription(desc string) string {
	return strings.Join(strings.Fields(strings.ToLower(desc)), " ")
}

func isInternalTransferTransaction(tx transactions.Transaction) bool {
	desc := normaliseDescription(tx.Description)

	for _, num := range accountNumberPattern.FindAllString(desc, -1) {
		if _, ok := ownAccountNumbers[num]; ok {
			return true
		}
	}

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

	data, err := io.ReadAll(file)
	if err != nil {
		return c.JSON(fiber.Map{"error": fmt.Sprintf("unable to read all transactions: %v", err)})
	}

	// Filter out internal transfers.
	txs, err := transactions.ParseTransactionsFromCSV(data, isInternalTransferTransaction)
	if err != nil {
		log.Errorf("unable to parse transactions from CSV: %v", err)
		return c.JSON(fiber.Map{"error": fmt.Sprintf("unable to parse transactions: %v", err)})
	}

	for i := range txs {
		txs[i].AccountUUID = account
	}

	existing, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return fmt.Errorf("unable to get existing transactions: %v", err)
	}

	for _, tx := range transactions.FilterNew(existing, txs) {
		if err := tx.TryClassify(); err != nil {
			log.Errorf("failed to classify transaction: %v", err)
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

	slices.SortFunc(txs, func(a, b transactions.Transaction) int {
		if a.EffectiveDate.Before(b.EffectiveDate) {
			return -1
		}
		if b.EffectiveDate.Before(a.EffectiveDate) {
			return 1
		}

		// Both dates are the same, sort by balance.
		if a.Balance+b.Amount == b.Balance {
			return -1
		} else {
			return 1
		}

	})

	return c.JSON(txs)
}

func (svc *service) categoriseTransactionHandler(c *fiber.Ctx) error {
	tx := transactions.Transaction{}
	err := json.Unmarshal(c.Body(), &tx)
	if err != nil {
		return fmt.Errorf("unable to unmarshal transaction from body: %v", err)
	}

	ctx := c.UserContext()
	err = tx.UpdateCategory(ctx, svc.store, tx.Category)
	if err != nil {
		return fmt.Errorf("unable to update transaction category: %v", err)
	}

	next, err := tx.GetNextUncategorised(ctx, svc.store)
	if err != nil {
		return fmt.Errorf("unable to get next transaction: %v", err)
	}

	log.Infof("Categorised transaction: %+v", tx)

	return c.JSON([]transactions.Transaction{tx, *next})
}

// func (svc *service) deleteTransactionHandler(c *fiber.Ctx) error {
// 	id := c.quer
// }

func (svc *service) downloadTransactionsHandler(c *fiber.Ctx) error {
	txs, err := transactions.GetAll(c.Context(), svc.store)
	if err != nil {
		return err
	}

	w := csv.NewWriter(c)
	defer w.Flush()
	for _, tx := range txs {
		err = w.Write([]string{tx.EffectiveDate.String(), tx.Description, strconv.FormatFloat(tx.Amount, 'f', 2, 64), tx.Category})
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

	ctx := context.Background()
	err := transactions.DeleteAllTransactionsByAccount(ctx, svc.store, id)
	if err != nil {
		return fmt.Errorf("unable to delete all transactions for account: %v", err)
	}

	return nil
}
