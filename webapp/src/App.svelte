<script lang="ts">
    import {
        getAllStores,
        getAllTransactions,
        getStoreGroups,
        getAllProjects,
        parseTransactions,
        reclassifyTransactions,
        type storeData,
        type storeGroup,
        type transaction,
        type project,
    } from "../types/transaction";

    import {
        updateAccounts,
        type account,
        getAllAccounts,
    } from "../types/account";

    import { onMount } from "svelte";
    import Settings from "./lib/components/Settings.svelte";
    import AccountSelect from "./lib/components/AccountSelect.svelte";
    import Stats from "./lib/components/Stats.svelte";
    import Stores from "./lib/components/Stores.svelte";
    import Table from "./lib/components/Table.svelte";
    import SortTransaction from "./lib/components/SortTransaction.svelte";
    import ProjectManager from "./lib/components/ProjectManager.svelte";
    import type { category } from "../types/category";
    import TransactionRow from "./lib/components/TransactionRow.svelte";

    let transactions: transaction[] = $state([]);
    let sortIndex: number = $state(0);

    const modeList = "LIST";
    const modeSort = "SORT";
    const modeStats = "STATS";
    const modeStores = "STORES";
    const modeProjects = "PROJECTS";
    let pageMode: number = $state(0);
    const modes = [modeList, modeSort, modeStats, modeStores, modeProjects];

    let accounts: account[] = $state([]);
    let storeInfo = $state<storeData>({ Stores: [], Rules: [] });
    let groups = $state<storeGroup[]>([]);
    let projects = $state<project[]>([]);
    let showSettings: boolean = $state(false);
    let showAccounts: boolean = $state(false);
    let pendingFile: File | null = null;
    let uploadError: string = $state("");
    let reclassifying: boolean = $state(false);
    let reclassifyMessage: string = $state("");

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });

    const categories: category[] = [
        { name: "Wages", emoji: "💵", kind: "income" },
        { name: "Mortgage", emoji: "🏦", kind: "expense" },
        { name: "Work", emoji: "💼", kind: "expense" },
        { name: "Transport", emoji: "🚗", kind: "expense" },
        { name: "House", emoji: "🏠", kind: "expense" },
        { name: "Groceries", emoji: "🥬", kind: "expense" },
        { name: "Utilities", emoji: "⚡", kind: "expense" },

        { name: "Insurance", emoji: "🗄️", kind: "expense" },
        { name: "Health", emoji: "💊", kind: "expense" },
        { name: "Sport", emoji: "🏃", kind: "expense" },
        { name: "Donations", emoji: "🙌", kind: "expense" },
        { name: "Personal", emoji: "💰", kind: "expense" },

        { name: "Dining", emoji: "☕", kind: "expense" },
        { name: "Gift", emoji: "🎁", kind: "expense" },
        { name: "Entertainment", emoji: "🎱", kind: "expense" },
        { name: "Travel", emoji: "✈️", kind: "expense" },
        { name: "Transfer", emoji: "↔️", kind: "transfer" },
        { name: "Skip", emoji: "⏩", kind: "other" },
        { name: "Back", emoji: "⏪", kind: "other" },
    ];

    function getNewSortIndex() {
        for (let i = 0; i < transactions.length; i++) {
            console.log(transactions[i].Category);
            if (!transactions[i].Hidden && transactions[i].Category == "") {
                sortIndex = i;
                return;
            }
            if (i == transactions.length - 1) {
                // We haven't found an empty transaction.
                sortIndex = -1;
                return;
            }
        }
    }

    async function refresh() {
        transactions = await getAllTransactions();
        accounts = await getAllAccounts();
        storeInfo = await getAllStores();
        groups = await getStoreGroups();
        projects = await getAllProjects();
        getNewSortIndex();
    }

    function handleFileUpload(e: Event) {
        const input = e.target as HTMLInputElement;
        const file = input.files?.[0];
        input.value = "";

        if (!file) {
            return;
        }

        pendingFile = file;
        uploadError = "";
        showAccounts = true;
    }

    async function selectAccount(uuid: string) {
        if (!pendingFile) {
            return;
        }

        const data = new FormData();
        data.append("file", pendingFile, pendingFile.name);
        data.append("account", uuid);

        showAccounts = false;
        uploadError = "";
        try {
            await parseTransactions(data);
        } catch (e) {
            uploadError = e instanceof Error ? e.message : String(e);
            showAccounts = true;
            return;
        }

        pendingFile = null;
        await refresh();
    }

    function cancelAccountSelection() {
        pendingFile = null;
        uploadError = "";
        showAccounts = false;
    }

    async function reclassifyAll() {
        if (reclassifying) {
            return;
        }
        if (!confirm("Reclassify all automatic and uncategorised transactions? Manual categories will be kept.")) {
            return;
        }
        reclassifying = true;
        reclassifyMessage = "";
        try {
            const result = await reclassifyTransactions();
            await refresh();
            reclassifyMessage = `Reclassified ${result.updated}; ${result.failed} failed.`;
        } catch (e) {
            reclassifyMessage = String(e);
        } finally {
            reclassifying = false;
        }
    }

    onMount(refresh);
</script>

{#snippet element()}
    {#if modes[pageMode] == modeList}
        {@render table()}
    {:else if modes[pageMode] == modeSort}
        {#if transactions[sortIndex]}
            <SortTransaction
                acct={accounts.find(
                    (a) => a.UUID === transactions[sortIndex].AccountUUID,
                )?.Name ?? ""}
                tx={transactions[sortIndex]}
                {categories}
                stores={storeInfo.Stores}
                {transactions}
                onRefresh={refresh}
                onChange={refresh}
            ></SortTransaction>
        {:else}
            <div class="mx-auto p-5">No transactions to sort.</div>
        {/if}
    {:else if modes[pageMode] == modeStats}
        {@render stats()}
    {:else if modes[pageMode] == modeStores}
        <Stores
            data={storeInfo}
            {groups}
            {transactions}
            {categories}
            onRefresh={refresh}
        ></Stores>
    {:else if modes[pageMode] == modeProjects}
        <ProjectManager
            {categories}
            bind:projects
            onRefresh={refresh}
        ></ProjectManager>
    {/if}
{/snippet}

{#snippet table()}
    <Table
        bind:accountArray={accounts}
        bind:transactions
        {categories}
        stores={storeInfo.Stores}
        {projects}
        onRefresh={refresh}
    ></Table>
{/snippet}

{#snippet stats()}
    <Stats
        bind:accountArray={accounts}
        bind:transactions
        {categories}
        stores={storeInfo.Stores}
        onRefresh={refresh}
    ></Stats>
{/snippet}

<main class="min-h-screen w-full bg-slate-600 font-[Cutive_Mono]">
    <div class="flex min-h-screen flex-col md:flex-row">
        <aside
            class="shrink-0 border-b border-dashed border-slate-400 bg-slate-200 p-5 text-slate-900 md:sticky md:top-0 md:h-screen md:w-64 md:border-b-0 md:border-r md:p-6"
        >
            <nav
                aria-label="Main navigation"
                class="flex flex-row flex-wrap gap-1 md:flex-col md:gap-0"
            >
                <p
                    class="mb-2 hidden px-3 text-xs uppercase tracking-widest text-slate-600 md:block"
                >
                    Pages
                </p>
                {#each modes as mode, index}
                    <button
                        type="button"
                        class="cursor-pointer border-b border-dashed border-slate-400 px-3 py-3 text-left text-lg transition-colors {pageMode === index
                            ? 'bg-slate-300 font-bold text-slate-900'
                            : 'text-slate-700 hover:bg-slate-300 hover:text-slate-900'}"
                        aria-current={pageMode === index ? "page" : undefined}
                        onclick={() => (pageMode = index)}
                    >
                        [ {mode} ]
                    </button>
                {/each}
            </nav>
        </aside>
        <div class="min-w-0 flex-1 p-5 md:p-8">
            <div
                class="mx-auto w-full border border-slate-300 bg-slate-100 p-6 text-slate-900 shadow-lg md:p-10"
            >
                <header class="mb-5 flex flex-col items-center">
                    <h1 class="text-4xl w-fit font-bold font-sans">🐜 Fine-Ants</h1>
                    <p class="text-xl w-fit text-slate-600">Finance Done Properly</p>
                </header>
                <div
                    class="mx-auto flex w-full flex-wrap items-center justify-center gap-5"
                >
                    <label
                        for="uploader"
                        class="hover:cursor-pointer hover:text-slate-500 text-lg"
                    >
                        [ UPLOAD ↥ ]
                    </label>
                    <a
                        class="hover:cursor-pointer hover:text-slate-500 text-lg"
                        href="/api/transaction/download"
                    >
                        [ DOWNLOAD ↧ ]
                    </a>
                    <button
                        class="hover:cursor-pointer hover:text-slate-500 text-lg disabled:opacity-50"
                        disabled={reclassifying}
                        onclick={reclassifyAll}
                    >
                        [ {reclassifying ? "RECLASSIFYING..." : "RECLASSIFY"} ]
                    </button>
                    <button
                        class="hover:cursor-pointer hover:text-slate-500 text-lg"
                        onclick={() => {
                            showSettings = !showSettings;
                        }}>[ SETTINGS ]</button
                    >
                </div>
                {#if reclassifyMessage}
                    <p class="mt-3 text-center text-slate-500">{reclassifyMessage}</p>
                {/if}
                {#if uploadError}
                    <p class="mt-3 text-center text-red-700">{uploadError}</p>
                {/if}
                {#if showAccounts}
                    <AccountSelect
                        accountArray={accounts}
                        onselect={selectAccount}
                        oncancel={cancelAccountSelection}
                    ></AccountSelect>
                {/if}
                {#if showSettings}
                    <Settings bind:accountArray={accounts}></Settings>
                {/if}
                <div class="w-full border border-dashed my-5"></div>
                <input
                    accept="text/csv"
                    id="uploader"
                    type="file"
                    class="hidden"
                    onchange={handleFileUpload}
                />
                <div class="flex gap-5 w-full min-w-0">
                    {@render element()}
                </div>
            </div>
        </div>
    </div>
</main>

<style>
    @import url("https://fonts.googleapis.com/css2?family=Cutive+Mono&display=swap");
</style>
