<script lang="ts">
    import {
        deleteRule,
        deleteStore,
        categoriseTransaction,
        identifyTransaction,
        updateStore,
        type store,
        type storeData,
        type storeGroup,
        type transaction,
    } from "../../../types/transaction";
    import type { category } from "../../../types/category";
    import IdentifyTransaction from "./IdentifyTransaction.svelte";

    let {
        data,
        groups,
        transactions,
        categories,
        onRefresh,
    }: {
        data: storeData;
        groups: storeGroup[];
        transactions: transaction[];
        categories: category[];
        onRefresh: () => void;
    } = $props();

    let bulkGroup = $state<storeGroup | null>(null);
    let activeSample = $state<string | null>(null);
    let bulkName = $state("");
    let bulkStoreID = $state("");
    let bulkExact = $state(true);
    let error = $state("");
    let editing = $state<Record<string, { name: string; category: string }>>({});

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });

    let autoToCheck = $derived(
        transactions
            .filter((t) => t.CategorySource === "auto" && t.Category)
            .sort((a, b) => a.CategoryConfidence - b.CategoryConfidence)
            .slice(0, 50),
    );

    async function setCategory(tx: transaction, cat: string) {
        error = "";
        try {
            await categoriseTransaction(tx, cat);
            onRefresh();
        } catch (e) {
            error = String(e);
        }
    }

    function storeName(id: string): string {
        return data.Stores.find((s) => s.ID === id)?.Name ?? "(unknown store)";
    }

    $effect(() => {
        const next: Record<string, { name: string; category: string }> = {};
        for (const s of data.Stores) {
            next[s.ID] = { name: s.Name, category: s.DefaultCategory };
        }
        editing = next;
    });

    function editValue(s: store) {
        return editing[s.ID] ?? { name: s.Name, category: s.DefaultCategory };
    }

    function setEdit(id: string, field: "name" | "category", value: string) {
        if (!editing[id]) {
            editing[id] = { name: "", category: "" };
        }
        editing[id][field] = value;
    }

    function startBulk(g: storeGroup) {
        bulkGroup = g;
        bulkName = "";
        bulkStoreID = "";
        bulkExact = true;
        error = "";
    }

    async function applyBulk() {
        if (!bulkGroup) return;
        error = "";
        try {
            await identifyTransaction({
                transactionID: bulkGroup.Samples[0].ID,
                storeID: bulkStoreID || undefined,
                newStoreName: bulkName.trim() || undefined,
                createRule: true,
                applyToMatching: true,
                descriptorKey: bulkGroup.DescriptorKey,
                exact: bulkExact,
                cardLast4: bulkGroup.CardLast4,
                accountUUID: bulkGroup.AccountUUID,
            });
            bulkGroup = null;
            onRefresh();
        } catch (e) {
            error = String(e);
        }
    }

    async function saveStore(s: store) {
        error = "";
        try {
            const v = editValue(s);
            await updateStore({ ...s, Name: v.name, DefaultCategory: v.category });
            onRefresh();
        } catch (e) {
            error = String(e);
        }
    }

    async function removeStore(s: store) {
        error = "";
        try {
            await deleteStore(s.ID);
            onRefresh();
        } catch (e) {
            error = String(e);
        }
    }

    async function removeRule(id: string) {
        error = "";
        try {
            await deleteRule(id);
            onRefresh();
        } catch (e) {
            error = String(e);
        }
    }
</script>

<div class="w-full flex flex-col gap-6 text-sm">
    {#if error}
        <p class="text-red-600">{error}</p>
    {/if}
    <section>
        <h2 class="text-lg font-bold">[ UNIDENTIFIED DESCRIPTORS ]</h2>
        {#if groups.length === 0}
            <p class="text-slate-500">All transactions have a store assigned.</p>
        {:else}
            <div class="flex flex-col gap-4 mt-3">
                {#each groups as g}
                    <div class="border border-slate-400 p-3">
                        <div class="flex flex-wrap gap-3 items-baseline">
                            <p class="font-bold">
                                {g.DescriptorKey || "(no merchant text)"}
                            </p>
                            <p class="text-slate-500">
                                [{g.Channel || "?"}{g.CardLast4
                                    ? ` / card ${g.CardLast4}`
                                    : ""}]
                            </p>
                            <p>{g.Count} tx · {money.format(g.Total)}</p>
                            {#if g.Generic}
                                <p class="text-amber-700">
                                    generic — identify individually
                                </p>
                            {:else if g.DescriptorKey}
                                <button
                                    class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                                    onclick={() => startBulk(g)}
                                >
                                    [ IDENTIFY GROUP ]
                                </button>
                            {/if}
                        </div>
                        <div class="flex flex-col gap-1 mt-2">
                            {#each g.Samples as tx}
                                <div class="flex flex-wrap gap-2 items-center">
                                    <p class="text-slate-500">
                                        {tx.EffectiveDate.toLocaleDateString("en-AU")}
                                    </p>
                                    <p>{money.format(tx.Amount)}</p>
                                    <p class="truncate">{tx.Description}</p>
                                    <button
                                        class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                                        onclick={() =>
                                            (activeSample =
                                                activeSample === tx.ID ? null : tx.ID)}
                                    >
                                        [ identify ]
                                    </button>
                                    {#if activeSample === tx.ID}
                                        <IdentifyTransaction
                                            {tx}
                                            stores={data.Stores}
                                            onDone={() => {
                                                activeSample = null;
                                                onRefresh();
                                            }}
                                        />
                                    {/if}
                                </div>
                            {/each}
                        </div>
                        {#if bulkGroup === g}
                            <div
                                class="border border-slate-500 p-2 mt-2 flex flex-col gap-2"
                            >
                                <p class="font-bold">
                                    Identify all {g.Count} matching transactions
                                </p>
                                <div class="flex flex-wrap gap-2">
                                    <select
                                        class="border border-slate-400 bg-slate-100 p-1"
                                        bind:value={bulkStoreID}
                                    >
                                        <option value="">Select store...</option>
                                        {#each data.Stores as s}
                                            <option value={s.ID}>{s.Name}</option>
                                        {/each}
                                    </select>
                                    <input
                                        class="border border-slate-400 bg-slate-100 p-1"
                                        placeholder="or new store name"
                                        bind:value={bulkName}
                                    />
                                    <label class="cursor-pointer">
                                        <input
                                            type="checkbox"
                                            bind:checked={bulkExact}
                                        /> Exact key
                                    </label>
                                    <button
                                        class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                                        onclick={applyBulk}
                                        disabled={!bulkStoreID &&
                                            !bulkName.trim()}
                                    >
                                        [ SAVE RULE ]
                                    </button>
                                </div>
                            </div>
                        {/if}
                    </div>
                {/each}
            </div>
        {/if}
    </section>

    <section>
        <h2 class="text-lg font-bold">[ STORES ]</h2>
        <div class="flex flex-col gap-2 mt-2">
            {#each data.Stores as s}
                {@const v = editValue(s)}
                <div class="flex flex-wrap gap-2 items-center">
                    <input
                        class="border border-slate-400 bg-slate-100 p-1"
                        value={v.name}
                        oninput={(e) => setEdit(s.ID, "name", e.currentTarget.value)}
                    />
                    <input
                        class="border border-slate-400 bg-slate-100 p-1"
                        placeholder="default category"
                        value={v.category}
                        oninput={(e) =>
                            setEdit(s.ID, "category", e.currentTarget.value)}
                    />
                    <button
                        class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                        onclick={() => saveStore(s)}
                    >
                        [ SAVE ]
                    </button>
                    <button
                        class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                        onclick={() => removeStore(s)}
                    >
                        [ DELETE ]
                    </button>
                </div>
            {/each}
        </div>
    </section>

    <section>
        <h2 class="text-lg font-bold">[ DESCRIPTOR RULES ]</h2>
        <div class="flex flex-col gap-2 mt-2">
            {#each data.Rules as r}
                <div class="flex flex-wrap gap-3 items-center">
                    <p class="font-bold">{storeName(r.StoreID)}</p>
                    <p>[ {r.DescriptorKey} ]</p>
                    <p class="text-slate-500">
                        {r.Exact ? "exact" : "partial"}{r.CardLast4
                            ? ` · card ${r.CardLast4}`
                            : ""}{r.AccountUUID ? ` · account ${r.AccountUUID}` : ""}
                    </p>
                    <button
                        class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                        onclick={() => removeRule(r.ID)}
                    >
                        [ DELETE ]
                    </button>
                </div>
            {/each}
        </div>
    </section>
</div>

<section>
    <h2 class="text-lg font-bold">
        [ AUTO-CLASSIFIED TO CHECK ] ({autoToCheck.length})
    </h2>
    <div class="flex flex-col gap-2 mt-2">
        {#each autoToCheck as tx}
            <div class="border border-slate-400 p-2 flex flex-wrap gap-2 items-center">
                <p class="text-slate-500">
                    {tx.EffectiveDate.toLocaleDateString("en-AU")}
                </p>
                <p>{money.format(tx.Amount)}</p>
                <p class="font-bold">
                    {data.Stores.find((s) => s.ID === tx.StoreID)?.Name ??
                        tx.Description}
                </p>
                {#if !data.Stores.find((s) => s.ID === tx.StoreID)}
                    <p class="text-slate-500 text-xs">[{tx.Description}]</p>
                {/if}
                <p class="text-slate-500">
                    {tx.Category} · {Math.round(tx.CategoryConfidence * 100)}%
                </p>
                <button
                    class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                    onclick={() => setCategory(tx, tx.Category)}
                >
                    [ CONFIRM ]
                </button>
                <select
                    class="border border-slate-400 bg-slate-100 p-1"
                    value=""
                    onchange={(e) => setCategory(tx, e.currentTarget.value)}
                >
                    <option value="">Change to...</option>
                    {#each categories as c}
                        <option value={c.name}>{c.name}</option>
                    {/each}
                </select>
            </div>
        {/each}
    </div>
</section>
