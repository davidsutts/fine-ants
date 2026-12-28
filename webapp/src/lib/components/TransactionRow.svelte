<script lang="ts">
    import type { category } from "../../../types/category";
    import {
        hideTransaction,
        type store,
        type transaction,
    } from "../../../types/transaction";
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
    let hiding = $state(false);
    let error = $state("");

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

    async function toggleHidden() {
        error = "";
        hiding = true;
        try {
            const updated = await hideTransaction(tx.ID, !tx.Hidden);
            tx.Hidden = updated.Hidden;
            onRefresh();
        } catch (e) {
            error = String(e);
        } finally {
            hiding = false;
        }
    }
</script>

<main>
    <div
        class="grid grid-cols-6 shrink mx-auto gap-5"
        class:opacity-50={tx.Hidden}
        onmouseover={focus}
        onmouseleave={unfocus}
        role="row"
    >
        <p class="col-span-1">
            {tx.EnteredDate.toLocaleDateString("en-AU")}
        </p>
        <p class="col-span-1 font-bold text-lg text-right pr-5"></p>
        <div class="col-span-3 flex flex-col min-w-0">
            <div class="flex gap-2 items-center min-w-0">
                <p
                    class="font-bold truncate min-w-0"
                    title={storeName || tx.Description}
                >
                    {storeName || tx.Description}
                </p>
                {#if storeName}
                    <p
                        class="text-slate-500 text-xs truncate min-w-0"
                        title={tx.Description}
                    >
                        [{tx.Description}]
                    </p>
                {:else}
                    <button
                        class="text-slate-500 hover:text-slate-800 cursor-pointer text-xs shrink-0 whitespace-nowrap"
                        onclick={() => (showIdentify = !showIdentify)}
                    >
                        [ identify ]
                    </button>
                {/if}
                {#if tx.Hidden}
                    <p class="text-slate-500 text-xs shrink-0 whitespace-nowrap">
                        [ hidden ]
                    </p>
                {/if}
                <button
                    class="text-slate-500 hover:text-slate-800 cursor-pointer text-xs shrink-0 whitespace-nowrap disabled:opacity-50 disabled:cursor-default"
                    class:invisible={!focused && !tx.Hidden}
                    onclick={toggleHidden}
                    disabled={hiding}
                >
                    [ {tx.Hidden ? "unhide" : "hide"} ]
                </button>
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
    {#if error}
        <p class="text-red-600 text-sm">{error}</p>
    {/if}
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
