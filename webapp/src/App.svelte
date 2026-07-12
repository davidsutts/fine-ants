<script lang="ts">
    import {
        categoriseTransaction,
        getAllTransactions,
        parseTransactions,
        type transaction,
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
    import SortTransaction from "./lib/components/SortTransaction.svelte";
    import type { category } from "../types/category";

    let transactions: transaction[] = $state([]);
    let sortIndex: number = $state(0);

    const modeList = "LIST";
    const modeSort = "SORT";
    const modeStats = "STATS";
    let pageMode: number = $state(2);
    const modes = [modeList, modeSort, modeStats];

    let accounts: account[] = $state([]);
    let showSettings: boolean = $state(false);
    let showAccounts: boolean = $state(false);
    let accountSelected: boolean = $state(false);

    let resolveAccountPromise: ((uuid: string) => void) | null = $state(null);
    let rejectAccountPromise: (() => void) | null = $state(null);

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });

    const categories: category[] = [
        { name: "Work", emoji: "💼" },
        { name: "Salary", emoji: "💰" },
        { name: "Transport", emoji: "🚗" },
        { name: "House", emoji: "🏠" },
        { name: "Groceries", emoji: "🥬" },
        { name: "Utilities", emoji: "⚡" },

        { name: "Insurance", emoji: "🗄️" },
        { name: "Health", emoji: "💊" },
        { name: "Sport", emoji: "🏃" },
        { name: "Donations", emoji: "🙌" },
        { name: "Personal", emoji: "💰" },

        { name: "Dining", emoji: "☕" },
        { name: "Gift", emoji: "🎁" },
        { name: "Entertainment", emoji: "🎱" },
        { name: "Travel", emoji: "✈️" },
        { name: "Transfer", emoji: "↔️" },
        { name: "Skip", emoji: "⏩" },
        { name: "Back", emoji: "⏪" },
    ];

    function getNewSortIndex() {
        for (let i = 0; i < transactions.length; i++) {
            console.log(transactions[i].Category);
            if (transactions[i].Category == "") {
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

    async function handleFileUpload(e: Event) {
        const input = e.target as HTMLInputElement;

        let files = input.files;
        if (files == null || files.length <= 0) {
            return;
        }

        let data = new FormData();
        data.append("file", files[0], files[0].name);

        accountSelected = false;
        showAccounts = true;
        accountSelected = true;
        let selectedUUID;
        try {
            selectedUUID = await new Promise<string>((resolve, reject) => {
                resolveAccountPromise = resolve;
                rejectAccountPromise = reject;
            });
        } catch {
            console.log("cancelling");
            showAccounts = false;
            return;
        }

        showAccounts = false;
        data.append("account", selectedUUID);

        await parseTransactions(data);
        transactions = await getAllTransactions();
        getNewSortIndex();
    }

    onMount(async () => {
        transactions = await getAllTransactions();
        accounts = await getAllAccounts();
        getNewSortIndex();
    });
</script>

{#snippet element()}
    {#if modes[pageMode] == modeList}
        {@render table()}
    {:else if modes[pageMode] == modeSort}
        <SortTransaction bind:accounts tx={transactions[sortIndex]} {categories}
        ></SortTransaction>
    {:else if modes[pageMode] == modeStats}
        {@render stats()}
    {/if}
{/snippet}

{#snippet table()}
    <div class="grid grid-cols-6 shrink mx-auto gap-5">
        {#each transactions as transaction}
            <p class="col-span-1">
                {transaction.EnteredDate.toLocaleDateString("en-AU")}
            </p>
            <p class="col-span-1 font-bold text-lg text-right pr-5"></p>
            <div class="col-span-3 flex flex-col">
                <p>{transaction.Description}</p>
                <p class="text-slate-500">{transaction.Category}</p>
            </div>
            <div class="col-span-1 flex flex-col">
                <p class="font-bold text-right">
                    {money.format(transaction.Amount)}
                </p>
                <div class="flex flex-row justify-between text-slate-500">
                    <p>BAL:</p>
                    {money.format(transaction.Balance)}
                </div>
            </div>
        {/each}
    </div>
{/snippet}

{#snippet stats()}
    <Stats bind:accountArray={accounts} bind:transactions {categories}></Stats>
{/snippet}

<main class="p-5 font-[Cutive_Mono] bg-slate-600 min-h-screen w-screen">
    <div class="bg-slate-200 p-10 w-fit mx-auto">
        <header class="mb-5 flex mx-auto w-fit items-center flex-col">
            <h1 class="text-4xl w-fit font-bold font-sans">🐜 Fine-Ants</h1>
            <p class="text-xl w-fit text-slate-500">Finance Done Properly</p>
        </header>
        <div class="flex gap-5 mx-auto w-fit">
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
                class="hover:cursor-pointer hover:text-slate-500 text-lg"
                onmousedown={() => (pageMode = (pageMode + 1) % modes.length)}
            >
                [ {modes[pageMode]} ]
            </button>
            <button
                class="hover:cursor-pointer hover:text-slate-500 text-lg"
                onclick={() => {
                    showSettings = !showSettings;
                }}>[ SETTINGS ]</button
            >
        </div>
        {#if showAccounts}
            <AccountSelect
                bind:accountArray={accounts}
                bind:resolver={resolveAccountPromise}
                bind:rejector={rejectAccountPromise}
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
        <div class="flex gap-5 w-full">
            {@render element()}
        </div>
    </div>
</main>

<style>
    @import url("https://fonts.googleapis.com/css2?family=Cutive+Mono&display=swap");
</style>
