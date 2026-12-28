<script lang="ts">
    import {
        identifyTransaction,
        suggestStore,
        type store,
        type storeSuggestion,
        type transaction,
    } from "../../../types/transaction";

    let {
        tx,
        stores,
        onDone,
    }: {
        tx: transaction;
        stores: store[];
        onDone: () => void;
    } = $props();

    let suggestions = $state<storeSuggestion[]>([]);
    let selectedStoreID = $state("");
    let newStoreName = $state("");
    let createRule = $state(true);
    let applyToMatching = $state(false);
    let exact = $state(true);
    let error = $state("");
    let saving = $state(false);

    $effect(() => {
        tx;
        suggestStore(tx).then((s) => {
            suggestions = s ?? [];
        });
    });

    function cardLast4(desc: string): string {
        const m = desc.match(/\s(\d{4})$/);
        return m ? m[1] : "";
    }

    async function save(storeID?: string, name?: string) {
        error = "";
        saving = true;
        try {
            await identifyTransaction({
                transactionID: tx.ID,
                storeID: storeID || undefined,
                newStoreName: name || undefined,
                createRule,
                applyToMatching: applyToMatching || createRule,
                exact,
                cardLast4: cardLast4(tx.Description),
            });
            onDone();
        } catch (e) {
            error = String(e);
        } finally {
            saving = false;
        }
    }
</script>

<div class="border border-slate-400 p-3 mt-2 flex flex-col gap-3 w-full text-sm">
    <div>
        <p class="font-bold">[ IDENTIFY STORE ]</p>
        <p class="text-slate-500">Raw: {tx.Description}</p>
    </div>
    {#if suggestions.length > 0}
        <div class="flex flex-col gap-1">
            <p class="text-slate-500">[ SUGGESTIONS ]</p>
            {#each suggestions as s}
                <button
                    class="text-left cursor-pointer hover:text-slate-500 disabled:opacity-50 disabled:cursor-default"
                    onclick={() => save(s.StoreID)}
                    disabled={saving}
                >
                    [ {s.StoreName} — {s.Reason} ]
                </button>
            {/each}
        </div>
    {/if}
    <div class="flex flex-wrap gap-2 items-center">
        <select
            class="border border-slate-400 bg-slate-100 p-1"
            bind:value={selectedStoreID}
        >
            <option value="">Select existing store...</option>
            {#each stores as s}
                <option value={s.ID}>{s.Name}</option>
            {/each}
        </select>
        <button
            class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500 disabled:opacity-50 disabled:cursor-default"
            onclick={() => save(selectedStoreID)}
            disabled={!selectedStoreID || saving}
        >
            [ USE STORE ]
        </button>
    </div>
    <div class="flex flex-wrap gap-2 items-center">
        <input
            class="border border-slate-400 bg-slate-100 p-1"
            placeholder="new store name"
            bind:value={newStoreName}
        />
        <button
            class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500 disabled:opacity-50 disabled:cursor-default"
            onclick={() => save(undefined, newStoreName)}
            disabled={!newStoreName.trim() || saving}
        >
            [ CREATE & ASSIGN ]
        </button>
    </div>
    <div class="flex flex-wrap gap-3">
        <label class="cursor-pointer hover:text-slate-500">
            <input
                type="checkbox"
                class="peer hidden"
                bind:checked={createRule}
            />
            <span>[</span><span class="invisible peer-checked:visible"
                >x</span
            ><span>]</span>
            Reuse for matching descriptors
        </label>
        {#if createRule}
            <label class="cursor-pointer hover:text-slate-500">
                <input type="checkbox" class="peer hidden" bind:checked={exact} />
                <span>[</span><span class="invisible peer-checked:visible"
                    >x</span
                ><span>]</span>
                Exact key
            </label>
        {/if}
        <label class="cursor-pointer hover:text-slate-500">
            <input
                type="checkbox"
                class="peer hidden"
                bind:checked={applyToMatching}
            />
            <span>[</span><span class="invisible peer-checked:visible"
                >x</span
            ><span>]</span>
            Apply to unassigned matches
        </label>
    </div>
    {#if error}
        <p class="text-red-600">{error}</p>
    {/if}
</div>
