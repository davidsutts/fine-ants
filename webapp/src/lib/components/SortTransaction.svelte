<script lang="ts">
    import type { account } from "../../../types/account";
    import type { category } from "../../../types/category";
    import type { store, transaction } from "../../../types/transaction";
    import {
        categoriseTransaction,
    } from "../../../types/transaction";
    import IdentifyTransaction from "./IdentifyTransaction.svelte";

    let {
        tx,
        onChange,
        acct = $bindable(),
        categories = $bindable(),
        stores,
        transactions,
        onRefresh,
        iterate = true,
        showDetails = true,
    }: {
        tx: transaction;
        onChange: Function;
        acct: string;
        categories: category[];
        stores: store[];
        transactions: transaction[];
        onRefresh: () => void;
        iterate?: boolean;
        showDetails?: boolean;
    } = $props();

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });

    let showIdentify = $state(false);

    let storeName = $derived(
        stores.find((s) => s.ID === tx.StoreID)?.Name ?? "",
    );

    let history = $derived.by(() => {
        const counts = new Map<string, number>();
        for (const t of transactions) {
            if (t.ID !== tx.ID && t.Category && (tx.StoreID ? t.StoreID === tx.StoreID : false)) {
                counts.set(t.Category, (counts.get(t.Category) ?? 0) + 1);
            }
        }
        return [...counts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 4);
    });

    let sourceLabel = $derived(
        tx.CategorySource === "auto"
            ? `auto · ${Math.round((tx.CategoryConfidence ?? 0) * 100)}%`
            : tx.CategorySource === "rule"
              ? "rule · 100%"
              : tx.CategorySource === "manual"
                ? "manual"
                : "",
    );

    let error = $state("");

    async function onCategorise(c: category) {
        error = "";
        try {
            let txs = await categoriseTransaction(tx, c.name);
            if (iterate && txs[1]) {
                tx = txs[1];
            }
            onChange();
        } catch (e) {
            error = String(e);
        }
    }
</script>

{#snippet categoryButton(c: category, index: number)}
    <button
        class="px-2 col-span-1 cursor-pointer hover:border-gray-400 hover:text-gray-400"
        onclick={() => onCategorise(c)}
    >
        <p class="text-slate-500">{index}</p>
        <p>{c.emoji}</p>
        <p>[ {c.name} ]</p>
    </button>
{/snippet}

<main>
    {#if tx != undefined}
        <div class="m-auto flex-col gap-5 flex">
            {#if showDetails}
                <div class="p-5 flex flex-col items-center gap-3">
                    <div class="flex justify-between w-full">
                        <p>
                            {tx.EffectiveDate.toLocaleDateString()}
                            [ {acct}]
                        </p>
                        <p>{tx.Category} {sourceLabel ? `[ ${sourceLabel} ]` : ""}</p>
                    </div>
                    <p class="text-5xl">
                        {money.format(tx.Amount)}
                    </p>
                    <p class="text-xl font-bold">
                        {storeName || "[ Unknown store ]"}
                    </p>
                    {#if history.length > 0}
                        <p class="text-slate-500 text-sm">
                            Store history: {history
                                .map(([c, n]) => `${c} (${n})`)
                                .join(", ")}
                        </p>
                    {/if}
                    <p>[ {tx.Description} ]</p>
                    {#if !storeName}
                        <button
                            class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                            onclick={() => (showIdentify = !showIdentify)}
                        >
                            [ IDENTIFY STORE ]
                        </button>
                        {#if showIdentify}
                            <IdentifyTransaction
                                {tx}
                                {stores}
                                onDone={() => {
                                    showIdentify = false;
                                    onRefresh();
                                }}
                            />
                        {/if}
                    {/if}
                </div>
            {/if}
            {#if error}
                <p class="text-red-600">{error}</p>
            {/if}
            <div class="w-full border border-dashed my-5"></div>
            <div class="grid grid-cols-5 gap-5">
                {#each categories as c, i}
                    {@render categoryButton(c, i + 1)}
                {/each}
            </div>
            <div class="w-full border border-dashed my-5"></div>
        </div>
    {:else}
        <div class="mx-auto p-5">No transaction selected.</div>
    {/if}
</main>
