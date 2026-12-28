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
        onRefresh,
        iterate = true,
        showDetails = true,
    }: {
        tx: transaction;
        onChange: Function;
        acct: string;
        categories: category[];
        stores: store[];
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

    async function onCategorise(c: category) {
        let txs = await categoriseTransaction(tx, c.name);
        if (iterate) {
            tx = txs[1];
        }
        onChange();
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
                        <p>{tx.Category}</p>
                    </div>
                    <p class="text-5xl">
                        {money.format(tx.Amount)}
                    </p>
                    <p class="text-xl font-bold">
                        {storeName || "[ Unknown store ]"}
                    </p>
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
