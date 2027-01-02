<script lang="ts">
    import type { account } from "../../../types/account";
    import type { category } from "../../../types/category";
    import type { project, store, transaction } from "../../../types/transaction";
    import TransactionRow from "./TransactionRow.svelte";

    let {
        accountArray = $bindable(),
        transactions = $bindable(),
        categories,
        stores,
        projects = [],
        onRefresh,
    }: {
        accountArray: account[];
        transactions: transaction[];
        categories: category[];
        stores: store[];
        projects?: project[];
        onRefresh: () => void;
    } = $props();

    let selectedMonth = $state("all");
    let sortAscending = $state(true);
    let showHidden = $state(false);

    function monthKey(tx: transaction): string {
        const d = tx.EffectiveDate;
        return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
    }

    let monthOptions = $derived.by(() => {
        const seen = new Map<string, string>();
        for (const tx of transactions) {
            const key = monthKey(tx);
            if (!seen.has(key)) {
                seen.set(
                    key,
                    tx.EffectiveDate.toLocaleDateString("en-AU", {
                        month: "short",
                        year: "numeric",
                    }),
                );
            }
        }
        return [...seen.entries()]
            .sort((a, b) => (a[0] < b[0] ? 1 : -1))
            .map(([value, label]) => ({ value, label }));
    });

    let visibleTransactions = $derived.by(() => {
        const filtered = transactions.filter((tx) => {
            if (!showHidden && tx.Hidden) return false;
            if (selectedMonth !== "all" && monthKey(tx) !== selectedMonth) {
                return false;
            }
            return true;
        });
        return filtered.sort((a, b) => {
            const diff =
                a.EffectiveDate.getTime() - b.EffectiveDate.getTime();
            if (diff !== 0) return sortAscending ? diff : -diff;
            // The API supplies a deterministic order for same-day rows.
            return 0;
        });
    });
</script>

<div class="flex flex-col gap-3 w-full">
    {#if transactions.length > 0}
        <div class="flex flex-wrap gap-3 items-center text-sm">
            <label class="flex items-center gap-2">
                <span>[ MONTH ]</span>
                <select
                    class="border border-slate-400 bg-slate-100 p-1"
                    bind:value={selectedMonth}
                >
                    <option value="all">all</option>
                    {#each monthOptions as m}
                        <option value={m.value}>{m.label}</option>
                    {/each}
                </select>
            </label>
            <button
                class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                onclick={() => (sortAscending = !sortAscending)}
            >
                [ DATE {sortAscending ? "↑" : "↓"} ]
            </button>
            <label class="cursor-pointer hover:text-slate-500">
                <input
                    type="checkbox"
                    class="peer hidden"
                    bind:checked={showHidden}
                />
                <span>[</span><span class="invisible peer-checked:visible"
                    >x</span
                ><span>]</span>
                Show hidden
            </label>
            <span class="text-slate-500">
                [ {visibleTransactions.length} shown ]
            </span>
        </div>
        {#if visibleTransactions.length === 0}
            <p class="text-slate-500 text-sm">No transactions to show.</p>
        {/if}
    {/if}
    <div class="overflow-x-auto">
        <div class="min-w-[48rem] flex flex-col">
            <div
                class="grid grid-cols-[7rem_minmax(0,1fr)_11rem_8rem_9rem] gap-4 items-center px-1 pb-1 text-xs text-slate-500 border-b border-slate-400"
            >
                <p>[ DATE ]</p>
                <p>[ DETAILS ]</p>
                <p>[ CATEGORY ]</p>
                <p class="text-right">[ AMOUNT ]</p>
                <p class="text-right">[ BALANCE ]</p>
            </div>
            {#each visibleTransactions as tx}
                <TransactionRow
                    {tx}
                    {categories}
                    {stores}
                    {projects}
                    {onRefresh}
                    acct={accountArray.find(
                        (a) => a.UUID === tx.AccountUUID,
                    )?.Name ?? ""}
                ></TransactionRow>
            {/each}
        </div>
    </div>
</div>
