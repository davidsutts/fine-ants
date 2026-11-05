import { apiRequest, method } from "../src/lib/api";

export type transaction = {
  ID: string;
  AccountUUID: string;
  EffectiveDate: Date;
  EnteredDate: Date;
  Description: string;
  Amount: number;
  Balance: number;
  Category: string;
};

const routeParseTransactions = "/api/transaction/parse";
const routeCategoriseTransactions = "/api/transaction/categorise";
const routeGetAllTransactions = "/api/transaction/get-all";

export function getAllTransactions(): Promise<transaction[]> {
  return apiRequest<transaction[]>(routeGetAllTransactions, method.GET).then(
    (txs: transaction[]) => {
      return txs.map((tx: transaction) => {
        return {
          ID: tx.ID,
          AccountUUID: tx.AccountUUID,
          EffectiveDate: new Date(tx.EffectiveDate),
          EnteredDate: new Date(tx.EnteredDate),
          Amount: tx.Amount,
          Description: tx.Description,
          Category: tx.Category,
          Balance: tx.Balance,
        };
      });
    },
  );
}

export function parseTransactions(data: FormData) {
  return apiRequest<null>(routeParseTransactions, method.POST, data);
}

export async function categoriseTransaction(
  tx: transaction,
  category: string,
): Promise<transaction[]> {
  tx.Category = category;
  return apiRequest<transaction[]>(
    routeCategoriseTransactions,
    method.POST,
    JSON.stringify(tx),
  ).then((txs: transaction[]) => {
    return txs.map((tx) => {
      return {
        ID: tx.ID,
        AccountUUID: tx.AccountUUID,
        EffectiveDate: new Date(tx.EffectiveDate),
        EnteredDate: new Date(tx.EnteredDate),
        Amount: tx.Amount,
        Description: tx.Description,
        Category: tx.Category,
        Balance: tx.Balance,
      }
    })
  });
}

// export async function deleteTransaction(id: string): Promise<boolean> {}
