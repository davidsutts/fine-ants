<script lang="ts">
    import type { category } from "../../../types/category";
    import type { store, transaction } from "../../../types/transaction";
    import IdentifyTransaction from "./IdentifyTransaction.svelte";
    import SortTransaction from "./SortTransaction.svelte";

    let {
        tx = $bindable(),
        acct,
        categories = $bindable(),
        stores,
        transactions,
        onRefresh,
    }: {
        tx: transaction;
        acct: string;
        categories: category[];
        stores: store[];
        transactions: transaction[];
        onRefresh: () => void;
    } = $props();

    let showSort = $state(false);
    let showIdentify = $state(false);
    let focused = $state(false);

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });

    let storeName = $derived(
        stores.find((s) => s.ID === tx.StoreID)?.Name ?? "",
    );

    function focus() {
        focused = true;
    }

    function unfocus() {
        focused = false;
    }

    function deleteTransaction(id: string) {}
</script>

<main>
    <div
        class="grid grid-cols-6 shrink mx-auto gap-5"
        onmouseover={focus}
        onmouseleave={unfocus}
        role="row"
    >
        <p class="col-span-1">
            {tx.EnteredDate.toLocaleDateString("en-AU")}
        </p>
        <p class="col-span-1 font-bold text-lg text-right pr-5"></p>
        <div class="col-span-3 flex flex-col">
            <div class="flex gap-2 items-center">
                <p class="font-bold">{storeName || tx.Description}</p>
                {#if storeName}
                    <p class="text-slate-500 text-xs">[{tx.Description}]</p>
                {:else}
                    <button
                        class="text-slate-500 hover:text-slate-800 cursor-pointer text-xs"
                        onclick={() => (showIdentify = !showIdentify)}
                    >
                        [ identify ]
                    </button>
                {/if}
                {#if focused}
                    <button
                        class="cursor-pointer"
                        onclick={() => deleteTransaction(tx.ID)}>🗑️</button
                    >
                {/if}
            </div>
            <button
                class="text-slate-500 hover:text-slate-800 cursor-pointer w-fit"
                onclick={() => {
                    showSort = !showSort;
                }}>{tx.Category ? tx.Category : "----"}</button
            >
        </div>
        <div class="col-span-1 flex flex-col">
            <p class="font-bold text-right">
                {money.format(tx.Amount)}
            </p>
            <div class="flex flex-row justify-between text-slate-500">
                <p>BAL:</p>
                {money.format(tx.Balance)}
            </div>
        </div>
    </div>
    {#if showIdentify}
        <div class="col-span-6">
            <IdentifyTransaction {tx} {stores} onDone={() => {
                showIdentify = false;
                onRefresh();
            }} />
        </div>
    {/if}
    {#if showSort}
        <SortTransaction
            onChange={() => {
                showSort = false;
                onRefresh();
            }}
            {tx}
            {categories}
            {stores}
            {transactions}
            {onRefresh}
            {acct}
            iterate={false}
            showDetails={false}
        ></SortTransaction>
    {/if}
</main>
