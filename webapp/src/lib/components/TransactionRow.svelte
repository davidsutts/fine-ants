<script lang="ts">
    import type { category } from "../../../types/category";
    import {
        categoriseTransaction,
        hideTransaction,
        assignProject,
        getAllProjects,
        type project,
        type store,
        type transaction,
    } from "../../../types/transaction";
    import IdentifyTransaction from "./IdentifyTransaction.svelte";

    let {
        tx = $bindable(),
        acct,
        categories,
        stores,
        projects = [],
        onRefresh,
    }: {
        tx: transaction;
        acct: string;
        categories: category[];
        stores: store[];
        projects?: project[];
        onRefresh: () => void;
    } = $props();

    let showIdentify = $state(false);
    let showProjectSelect = $state(false);
    let hiding = $state(false);
    let categorising = $state(false);
    let assigningProject = $state(false);
    let error = $state("");

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });

    let storeName = $derived(
        stores.find((s) => s.ID === tx.StoreID)?.Name ?? "",
    );

    let projectName = $derived(
        projects.find((p) => p.ID === tx.ProjectID)?.Name ?? "",
    );

    let incomeCategories = $derived(
        categories.filter((c) => c.kind === "income"),
    );
    let expenseCategories = $derived(
        categories.filter((c) => c.kind === "expense"),
    );
    let otherCategories = $derived(
        categories.filter((c) => c.kind === "transfer" || c.kind === "other"),
    );
    let hasKnownCategory = $derived(
        categories.some((c) => c.name === tx.Category),
    );

    let sourceLabel = $derived(
        tx.CategorySource === "auto"
            ? `auto · ${Math.round((tx.CategoryConfidence ?? 0) * 100)}%`
            : tx.CategorySource === "rule"
              ? "rule · 100%"
              : tx.CategorySource === "manual"
                ? "manual"
                : "",
    );

    async function setCategory(name: string, select?: HTMLSelectElement) {
        error = "";
        if (name === tx.Category) return;
        categorising = true;
        try {
            const updated = await categoriseTransaction(tx, name);
            if (updated[0]) {
                tx.Category = updated[0].Category;
                tx.CategorySource = updated[0].CategorySource;
                tx.CategoryConfidence = updated[0].CategoryConfidence;
                tx.Hidden = updated[0].Hidden;
            }
            onRefresh();
        } catch (e) {
            if (select) select.value = tx.Category;
            error = String(e);
        } finally {
            categorising = false;
        }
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

    async function setProject(projectID: string) {
        error = "";
        assigningProject = true;
        try {
            const updated = await assignProject(tx.ID, projectID);
            tx.ProjectID = updated.ProjectID;
            showProjectSelect = false;
            onRefresh();
        } catch (e) {
            error = String(e);
        } finally {
            assigningProject = false;
        }
    }
</script>

<main class="group border-b border-slate-300">
    <div
        class="grid grid-cols-[7rem_minmax(0,1fr)_11rem_8rem_9rem] gap-4 items-center py-2 px-1 hover:bg-slate-300/40 transition-colors"
        class:opacity-60={tx.Hidden}
    >
        <div class="min-w-0 text-xs">
            <p
                class="whitespace-nowrap"
                title={tx.EnteredDate.toLocaleDateString("en-AU")}
            >
                {tx.EffectiveDate.toLocaleDateString("en-AU")}
            </p>
            {#if acct}
                <p class="text-slate-500 truncate" title={acct}>{acct}</p>
            {/if}
        </div>
        <div class="min-w-0">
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
                {#if projectName}
                    <p
                        class="text-blue-600 text-xs shrink-0 whitespace-nowrap"
                        title={projects.find((p) => p.ID === tx.ProjectID)
                            ?.Description ?? ""}
                    >
                        [ 📁 {projectName} ]
                    </p>
                {/if}
                <button
                    class="text-slate-500 hover:text-slate-800 cursor-pointer text-xs shrink-0 whitespace-nowrap disabled:opacity-50 disabled:cursor-default {tx.Hidden
                        ? 'opacity-100'
                        : 'opacity-0 group-hover:opacity-100 focus:opacity-100'}"
                    onclick={toggleHidden}
                    disabled={hiding}
                >
                    [ {tx.Hidden ? "unhide" : "hide"} ]
                </button>
                <button
                    class="text-slate-500 hover:text-slate-800 cursor-pointer text-xs shrink-0 whitespace-nowrap disabled:opacity-50 disabled:cursor-default opacity-0 group-hover:opacity-100 focus:opacity-100"
                    onclick={() => (showProjectSelect = !showProjectSelect)}
                    disabled={assigningProject}
                >
                    [ {projectName ? "change project" : "+ project"} ]
                </button>
            </div>
            {#if error}
                <p class="text-red-600 text-xs mt-0.5">{error}</p>
            {/if}
        </div>
        <div class="min-w-0 flex flex-col gap-0.5">
            <select
                class="w-full border bg-slate-100 px-1 py-0.5 text-xs cursor-pointer disabled:opacity-50"
                class:border-amber-600={!tx.Category}
                class:border-slate-400={!!tx.Category}
                value={tx.Category}
                onchange={(e) =>
                    setCategory(e.currentTarget.value, e.currentTarget)}
                disabled={categorising}
                title="Set category"
            >
                <option value="" disabled>-- uncategorised --</option>
                {#if tx.Category && !hasKnownCategory}
                    <option value={tx.Category}>{tx.Category}</option>
                {/if}
                <optgroup label="INCOME">
                    {#each incomeCategories as c}
                        <option value={c.name}>{c.emoji} {c.name}</option>
                    {/each}
                </optgroup>
                <optgroup label="EXPENSES">
                    {#each expenseCategories as c}
                        <option value={c.name}>{c.emoji} {c.name}</option>
                    {/each}
                </optgroup>
                {#if otherCategories.length > 0}
                    <optgroup label="TRANSFERS / OTHER">
                        {#each otherCategories as c}
                            <option value={c.name}>{c.emoji} {c.name}</option>
                        {/each}
                    </optgroup>
                {/if}
            </select>
            {#if sourceLabel}
                <p class="text-[10px] text-slate-500 leading-none pl-0.5">
                    {sourceLabel}
                </p>
            {/if}
        </div>
        <div class="text-right whitespace-nowrap tabular-nums">
            <p
                class="font-bold text-base"
                class:text-red-600={tx.Amount < 0}
                class:text-emerald-700={tx.Amount > 0}
            >
                {money.format(tx.Amount)}
            </p>
        </div>
        <div
            class="text-right whitespace-nowrap text-xs text-slate-500 tabular-nums"
        >
            {money.format(tx.Balance)}
        </div>
    </div>
    {#if showIdentify}
        <div class="py-2">
            <IdentifyTransaction
                {tx}
                {stores}
                onDone={() => {
                    showIdentify = false;
                    onRefresh();
                }}
            />
        </div>
    {/if}
    {#if showProjectSelect}
        <div class="py-2 px-1">
            <div class="flex gap-2 items-center">
                <span class="text-xs text-slate-500">Project:</span>
                <select
                    class="border border-slate-400 bg-slate-100 px-1 py-0.5 text-xs cursor-pointer"
                    onchange={(e) => setProject(e.currentTarget.value)}
                    disabled={assigningProject}
                >
                    <option value="">-- no project --</option>
                    {#each projects as p}
                        <option value={p.ID} selected={p.ID === tx.ProjectID}>
                            {p.Name}
                        </option>
                    {/each}
                </select>
                <button
                    class="text-xs text-slate-500 hover:text-slate-800 cursor-pointer"
                    onclick={() => (showProjectSelect = false)}
                >
                    [ cancel ]
                </button>
            </div>
        </div>
    {/if}
</main>
