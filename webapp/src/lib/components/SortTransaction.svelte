<script lang="ts">
    import type { account } from "../../../types/account";
    import type { category } from "../../../types/category";
    import {
        categoriseTransaction,
        type transaction,
    } from "../../../types/transaction";

    let {
        tx,
        accounts = $bindable(),
        categories = $bindable(),
    }: {
        tx: transaction;
        accounts: account[];
        categories: category[];
    } = $props();

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });

    async function onCategorise(c: category) {
        let txs = await categoriseTransaction(tx, c.name);
        tx = txs[1];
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
            <div class="p-5 flex flex-col items-center gap-3">
                <div class="flex justify-between w-full">
                    <p>
                        {tx.EffectiveDate.toLocaleDateString()}
                        [
                        {accounts.find((a) => a.UUID === tx.AccountUUID)?.Name}
                        ]
                    </p>
                    <p>{tx.Category}</p>
                </div>
                <p class="text-5xl">
                    {money.format(tx.Amount)}
                </p>
                <p>[ {tx.Description} ]</p>
            </div>
            <div class="w-full border border-dashed my-5"></div>
            <div class="grid grid-cols-5 gap-5">
                {#each categories as c, i}
                    {@render categoryButton(c, i + 1)}
                {/each}
            </div>
        </div>
    {:else}
        <div class="mx-auto p-5">No transaction selected.</div>
    {/if}
</main>
