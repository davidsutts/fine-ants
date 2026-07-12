<script lang="ts">
    import type { category } from "../../../types/category";
    import type { transaction } from "../../../types/transaction";
    import SortTransaction from "./SortTransaction.svelte";

    let {
        tx = $bindable(),
        acct,
        categories = $bindable(),
    }: {
        tx: transaction;
        acct: string;
        categories: category[];
    } = $props();

    let showSort = $state(false);

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });
</script>

<main>
    <div class="grid grid-cols-6 shrink mx-auto gap-5">
        <p class="col-span-1">
            {tx.EnteredDate.toLocaleDateString("en-AU")}
        </p>
        <p class="col-span-1 font-bold text-lg text-right pr-5"></p>
        <div class="col-span-3 flex flex-col">
            <p>{tx.Description}</p>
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
    {#if showSort}
        <SortTransaction
            {tx}
            {categories}
            {acct}
            iterate={false}
            showDetails={false}
        ></SortTransaction>
    {/if}
</main>
