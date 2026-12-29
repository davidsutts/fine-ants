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
  StoreID: string;
  CategorySource: string;
  CategoryConfidence: number;
  Hidden: boolean;
  InternalTransfer: boolean;
};

const routeParseTransactions = "/api/transaction/parse";
const routeCategoriseTransactions = "/api/transaction/categorise";
const routeGetAllTransactions = "/api/transaction/get-all";

function mapTransaction(tx: transaction): transaction {
  return {
    ID: tx.ID,
    AccountUUID: tx.AccountUUID,
    EffectiveDate: new Date(tx.EffectiveDate),
    EnteredDate: new Date(tx.EnteredDate),
    Amount: tx.Amount,
    Description: tx.Description,
    Category: tx.Category,
    Balance: tx.Balance,
    StoreID: tx.StoreID ?? "",
    CategorySource: tx.CategorySource ?? "",
    CategoryConfidence: tx.CategoryConfidence ?? 0,
    Hidden: tx.Hidden ?? false,
    InternalTransfer: tx.InternalTransfer ?? false,
  };
}

export function getAllTransactions(): Promise<transaction[]> {
  return apiRequest<transaction[]>(routeGetAllTransactions, method.GET).then(
    (txs: transaction[]) => txs.map(mapTransaction),
  );
}

export function parseTransactions(data: FormData) {
  return apiRequest<null>(routeParseTransactions, method.POST, data);
}

export async function categoriseTransaction(
  tx: transaction,
  category: string,
): Promise<transaction[]> {
  return apiRequest<transaction[]>(
    routeCategoriseTransactions,
    method.POST,
    JSON.stringify({ ...tx, Category: category }),
  ).then((txs: transaction[]) => txs.map(mapTransaction));
}

export function hideTransaction(
  id: string,
  hidden: boolean,
): Promise<transaction> {
  return apiRequest<transaction>(
    "/api/transaction/hide",
    method.POST,
    JSON.stringify({ ID: id, hidden }),
  ).then(mapTransaction);
}

export type store = {
  ID: string;
  Name: string;
  DefaultCategory: string;
};

export type storeRule = {
  ID: string;
  StoreID: string;
  DescriptorKey: string;
  Exact: boolean;
  CardLast4: string;
  AccountUUID: string;
};

export type storeData = {
  Stores: store[];
  Rules: storeRule[];
};

export type storeSuggestion = {
  StoreID: string;
  StoreName: string;
  Score: number;
  Reason: string;
  Confidence: number;
};

export type identifyRequest = {
  transactionID: string;
  storeID?: string;
  newStoreName?: string;
  defaultCategory?: string;
  createRule?: boolean;
  applyToMatching?: boolean;
  descriptorKey?: string;
  exact?: boolean;
  cardLast4?: string;
  accountUUID?: string;
};

const routeGetAllStores = "/api/store/get-all";
const routeCreateStore = "/api/store/create";
const routeUpdateStore = "/api/store/update";
const routeDeleteStore = "/api/store/delete";
const routeCreateRule = "/api/store/rule/create";
const routeDeleteRule = "/api/store/rule/delete";
const routeSuggestStore = "/api/store/suggest";
const routeIdentifyTransaction = "/api/transaction/identify";

export function getAllStores(): Promise<storeData> {
  return apiRequest<storeData>(routeGetAllStores, method.GET);
}

export function createStore(
  name: string,
  defaultCategory = "",
): Promise<store> {
  return apiRequest<store>(
    routeCreateStore,
    method.POST,
    JSON.stringify({ name, defaultCategory }),
  );
}

export function updateStore(s: store): Promise<store> {
  return apiRequest<store>(routeUpdateStore, method.POST, JSON.stringify(s));
}

export function deleteStore(id: string) {
  return apiRequest<null>(`${routeDeleteStore}/${id}`, method.POST);
}

export function createRule(r: Omit<storeRule, "ID">): Promise<storeRule> {
  return apiRequest<storeRule>(
    routeCreateRule,
    method.POST,
    JSON.stringify(r),
  );
}

export function deleteRule(id: string) {
  return apiRequest<null>(`${routeDeleteRule}/${id}`, method.POST);
}

export function suggestStore(tx: transaction): Promise<storeSuggestion[]> {
  return apiRequest<storeSuggestion[]>(
    routeSuggestStore,
    method.POST,
    JSON.stringify(tx),
  );
}

export function identifyTransaction(req: identifyRequest): Promise<{
  updated: transaction[];
  store: string;
  rule: storeRule;
}> {
  return apiRequest<{
    updated: transaction[];
    store: string;
    rule: storeRule;
  }>(routeIdentifyTransaction, method.POST, JSON.stringify(req)).then((res) => ({
    ...res,
    updated: (res.updated ?? []).map(mapTransaction),
  }));
}

export type storeGroup = {
  DescriptorKey: string;
  CardLast4: string;
  AccountUUID: string;
  Channel: string;
  Generic: boolean;
  Count: number;
  Total: number;
  Samples: transaction[];
};

const routeStoreGroups = "/api/store/groups";

export function getStoreGroups(): Promise<storeGroup[]> {
  return apiRequest<storeGroup[]>(routeStoreGroups, method.GET).then(
    (groups: storeGroup[]) =>
      groups.map((g) => ({
        ...g,
        Samples: (g.Samples ?? []).map(mapTransaction),
      })),
  );
}
