<script lang="ts">
    import { type account } from "../../../types/account";
    import { type category } from "../../../types/category";
    import {
        categoriseTransaction,
        type store,
        type transaction,
    } from "../../../types/transaction";

    let {
        accountArray = $bindable(),
        transactions = $bindable(),
        categories,
        stores = [],
        onRefresh,
    }: {
        accountArray: account[];
        transactions: transaction[];
        categories: category[];
        stores?: store[];
        onRefresh?: () => void;
    } = $props();

    type MonthDescriptor = {
        key: string;
        shortLabel: string;
        fullLabel: string;
    };

    type MonthBucket = MonthDescriptor & {
        spend: number;
        mortgage: number;
        income: number;
        net: number;
        count: number;
    };

    type CategoryTotal = {
        name: string;
        emoji: string;
        amount: number;
        count: number;
        share: number;
    };

    let selectedAccounts = $state<string[]>([]);
    const seenAccounts = new Set<string>();

    $effect(() => {
        for (const acc of accountArray) {
            if (!seenAccounts.has(acc.UUID)) {
                seenAccounts.add(acc.UUID);
                selectedAccounts.push(acc.UUID);
            }
        }
    });

    let period = $state("12");
    const periods = [
        { value: "3", label: "3M" },
        { value: "6", label: "6M" },
        { value: "12", label: "12M" },
        { value: "all", label: "ALL" },
    ];

    let selectedMonths = $state<string[]>([]);
    let lastRangeKey = "";
    let selectedCategory = $state<string | null>(null);
    let updatingID = $state<string | null>(null);
    let detailError = $state("");

    const money = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
    });
    const compactMoney = Intl.NumberFormat("en-AU", {
        currency: "AUD",
        style: "currency",
        notation: "compact",
        maximumFractionDigits: 1,
    });
    const percent = Intl.NumberFormat("en-AU", {
        maximumFractionDigits: 1,
        minimumFractionDigits: 0,
    });

    function monthKey(d: Date): string {
        return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
    }

    function keyToDate(key: string): Date {
        const [year, month] = key.split("-").map(Number);
        return new Date(year, month - 1, 1);
    }

    function shiftMonth(d: Date, delta: number): Date {
        return new Date(d.getFullYear(), d.getMonth() + delta, 1);
    }

    function shortMonthLabel(d: Date): string {
        return d.toLocaleDateString("en-AU", {
            month: "short",
            year: "2-digit",
        });
    }

    function fullMonthLabel(d: Date): string {
        return d.toLocaleDateString("en-AU", {
            month: "long",
            year: "numeric",
        });
    }

    function categoryInfo(name: string) {
        const match = categories.find((c) => c.name === name);
        if (match) return { name: match.name, emoji: match.emoji, kind: match.kind };
        if (name === "Salary") {
            return { name: "Salary", emoji: "💵", kind: "income" as const };
        }
        return {
            name: name || "uncategorised",
            emoji: "•",
            kind: "expense" as const,
        };
    }

    let accountTransactions = $derived(
        transactions.filter(
            (tx) => !tx.Hidden && selectedAccounts.includes(tx.AccountUUID),
        ),
    );

    let analysisTransactions = $derived(
        accountTransactions.filter((tx) => {
            const info = categoryInfo(tx.Category);
            if (info.kind === "transfer" || info.kind === "other") return false;
            if (tx.InternalTransfer && info.name !== "Mortgage") return false;
            return true;
        }),
    );

    let rangeMonths: MonthDescriptor[] = $derived.by(() => {
        if (analysisTransactions.length === 0) return [];

        let earliest = analysisTransactions[0].EffectiveDate;
        let latest = earliest;
        for (const tx of analysisTransactions) {
            if (tx.EffectiveDate < earliest) earliest = tx.EffectiveDate;
            if (tx.EffectiveDate > latest) latest = tx.EffectiveDate;
        }

        const earliestMonth = keyToDate(monthKey(earliest));
        const latestMonth = keyToDate(monthKey(latest));
        let startMonth = earliestMonth;
        if (period !== "all") {
            startMonth = shiftMonth(latestMonth, -(Number(period) - 1));
            if (startMonth < earliestMonth) startMonth = earliestMonth;
        }

        const months: MonthDescriptor[] = [];
        for (
            let cursor = startMonth;
            cursor <= latestMonth;
            cursor = shiftMonth(cursor, 1)
        ) {
            months.push({
                key: monthKey(cursor),
                shortLabel: shortMonthLabel(cursor),
                fullLabel: fullMonthLabel(cursor),
            });
        }
        return months;
    });

    $effect(() => {
        const keys = rangeMonths.map((m) => m.key);
        const joined = keys.join(",");
        if (joined !== lastRangeKey) {
            lastRangeKey = joined;
            selectedMonths = keys;
        }
    });

    let buckets: MonthBucket[] = $derived.by(() => {
        const selected = new Set(selectedMonths);
        const months = rangeMonths.filter((m) => selected.has(m.key));
        if (months.length === 0) return [];

        const map = new Map<string, MonthBucket>();
        for (const m of months) {
            map.set(m.key, {
                ...m,
                spend: 0,
                mortgage: 0,
                income: 0,
                net: 0,
                count: 0,
            });
        }

        for (const tx of analysisTransactions) {
            const bucket = map.get(monthKey(tx.EffectiveDate));
            if (!bucket) continue;
            const info = categoryInfo(tx.Category);
            if (info.kind === "transfer" || info.kind === "other") continue;
            if (info.kind === "income") {
                if (tx.Amount > 0) bucket.income += tx.Amount;
            } else if (tx.Amount !== 0) {
                const spent = -tx.Amount;
                bucket.spend += spent;
                if (info.name === "Mortgage") bucket.mortgage += spent;
            }
            bucket.count++;
        }

        for (const b of map.values()) b.net = b.income - b.spend;
        return months.map((m) => map.get(m.key)!);
    });

    let monthlyRows = $derived(
        buckets
            .map((b, i) => {
                const prev = i > 0 ? buckets[i - 1] : null;
                let spendChange: number | null = null;
                if (prev && prev.spend > 0) {
                    spendChange = ((b.spend - prev.spend) / prev.spend) * 100;
                }
                return { ...b, spendChange };
            })
            .reverse(),
    );

    let totals = $derived.by(() => {
        let spend = 0;
        let mortgage = 0;
        let income = 0;
        let net = 0;
        let count = 0;
        for (const b of buckets) {
            spend += b.spend;
            mortgage += b.mortgage;
            income += b.income;
            net += b.net;
            count += b.count;
        }
        const months = buckets.length || 1;
        return {
            spend,
            mortgage,
            income,
            net,
            count,
            avgSpend: spend / months,
            avgMortgage: mortgage / months,
            avgIncome: income / months,
            savingsRate: income > 0 ? (net / income) * 100 : null,
            latest: monthlyRows[0] ?? null,
            monthCount: buckets.length,
        };
    });

    let categoryTotals: CategoryTotal[] = $derived.by(() => {
        const keys = new Set(buckets.map((b) => b.key));
        const map = new Map<string, { amount: number; count: number }>();
        let totalSpend = 0;
        for (const tx of analysisTransactions) {
            if (!keys.has(monthKey(tx.EffectiveDate)) || tx.Amount === 0) continue;
            const info = categoryInfo(tx.Category);
            if (info.kind !== "expense") continue;
            const entry = map.get(info.name) ?? { amount: 0, count: 0 };
            entry.amount += -tx.Amount;
            entry.count++;
            map.set(info.name, entry);
            totalSpend += -tx.Amount;
        }
        return [...map.entries()]
            .sort((a, b) => b[1].amount - a[1].amount)
            .map(([name, entry]) => ({
                name,
                emoji: categories.find((c) => c.name === name)?.emoji ?? "•",
                amount: entry.amount,
                count: entry.count,
                share:
                    totalSpend > 0 && entry.amount > 0
                        ? (entry.amount / totalSpend) * 100
                        : 0,
            }));
    });

    let incomeTotals: CategoryTotal[] = $derived.by(() => {
        const keys = new Set(buckets.map((b) => b.key));
        const map = new Map<string, { amount: number; count: number }>();
        let totalIncome = 0;
        for (const tx of analysisTransactions) {
            if (!keys.has(monthKey(tx.EffectiveDate)) || tx.Amount <= 0) continue;
            const info = categoryInfo(tx.Category);
            if (info.kind !== "income") continue;
            const entry = map.get(info.name) ?? { amount: 0, count: 0 };
            entry.amount += tx.Amount;
            entry.count++;
            map.set(info.name, entry);
            totalIncome += tx.Amount;
        }
        return [...map.entries()]
            .sort((a, b) => b[1].amount - a[1].amount)
            .map(([name, entry]) => ({
                name,
                emoji: categories.find((c) => c.name === name)?.emoji ?? "•",
                amount: entry.amount,
                count: entry.count,
                share: totalIncome > 0 ? (entry.amount / totalIncome) * 100 : 0,
            }));
    });

    let incomeCategories = $derived(
        categories.filter((c) => c.kind === "income"),
    );
    let expenseCategories = $derived(
        categories.filter((c) => c.kind === "expense"),
    );
    let otherCategories = $derived(
        categories.filter((c) => c.kind === "transfer" || c.kind === "other"),
    );

    let selectedCategoryTransactions = $derived.by(() => {
        if (!selectedCategory) return [];
        const keys = new Set(buckets.map((b) => b.key));
        return analysisTransactions
            .filter((tx) => {
                if (!keys.has(monthKey(tx.EffectiveDate))) return false;
                if (tx.Amount === 0) return false;
                return categoryInfo(tx.Category).name === selectedCategory;
            })
            .sort(
                (a, b) =>
                    b.EffectiveDate.getTime() - a.EffectiveDate.getTime(),
            );
    });

    let selectedCategoryTotal = $derived.by(() => {
        if (!selectedCategory) return 0;
        const isIncome = categoryInfo(selectedCategory).kind === "income";
        return selectedCategoryTransactions.reduce(
            (sum, tx) => sum + (isIncome ? tx.Amount : -tx.Amount),
            0,
        );
    });

    function storeName(tx: transaction): string {
        return stores.find((s) => s.ID === tx.StoreID)?.Name ?? "";
    }

    function accountName(tx: transaction): string {
        return (
            accountArray.find((a) => a.UUID === tx.AccountUUID)?.Name ?? ""
        );
    }

    async function recategorise(
        tx: transaction,
        name: string,
        select?: HTMLSelectElement,
    ) {
        detailError = "";
        if (!name || name === tx.Category) return;
        updatingID = tx.ID;
        try {
            const updated = await categoriseTransaction(tx, name);
            if (updated[0]) {
                tx.Category = updated[0].Category;
                tx.CategorySource = updated[0].CategorySource;
                tx.CategoryConfidence = updated[0].CategoryConfidence;
                tx.Hidden = updated[0].Hidden;
            }
            onRefresh?.();
        } catch (e) {
            if (select) select.value = tx.Category;
            detailError = String(e);
        } finally {
            updatingID = null;
        }
    }

    let topSpendCategory = $derived(
        categoryTotals.find(
            (c) => c.name !== "Mortgage" && c.amount > 0,
        ) ?? null,
    );
    let maxCategoryAmount = $derived(
        categoryTotals.reduce(
            (max, c) =>
                c.name === "Mortgage" ? max : Math.max(max, c.amount),
            0,
        ) || 1,
    );
    let maxIncomeAmount = $derived(
        incomeTotals.length > 0 ? incomeTotals[0].amount : 1,
    );
    let maxMonthValue = $derived(
        buckets.reduce(
            (max, b) => Math.max(max, b.spend - b.mortgage, b.income),
            0,
        ) || 1,
    );
    let rangeLabel = $derived(
        buckets.length > 0
            ? buckets.length === 1
                ? buckets[0].fullLabel
                : `${buckets[0].fullLabel} — ${buckets[buckets.length - 1].fullLabel}`
            : "",
    );

    function barHeight(value: number): string {
        if (value <= 0) return "0%";
        return `${Math.min(100, Math.max(1, (value / maxMonthValue) * 100))}%`;
    }

    function categoryWidth(amount: number): string {
        if (amount <= 0 || maxCategoryAmount <= 0) return "0%";
        return `${Math.min(100, Math.max(1, (amount / maxCategoryAmount) * 100))}%`;
    }

    function incomeCategoryWidth(amount: number): string {
        if (amount <= 0 || maxIncomeAmount <= 0) return "0%";
        return `${Math.max(1, (amount / maxIncomeAmount) * 100)}%`;
    }

    function changeLabel(change: number | null): string {
        if (change === null) return "—";
        const sign = change > 0 ? "+" : "";
        return `${sign}${percent.format(change)}%`;
    }
</script>

{#snippet statCard(label: string, value: string, sub: string, tone = "")}
    <div class="border border-slate-400 p-3 flex flex-col gap-1 min-w-0">
        <p class="text-slate-500 text-xs">[ {label} ]</p>
        <p class="text-xl font-bold truncate {tone}" title={value}>{value}</p>
        <p class="text-xs text-slate-500 truncate" title={sub}>{sub}</p>
    </div>
{/snippet}

{#snippet categoryRow(cat: CategoryTotal, barClass: string, width: string)}
    <button
        class="flex items-center gap-3 text-left px-1 py-1 cursor-pointer hover:bg-slate-300/50 transition-colors {selectedCategory ===
        cat.name
            ? 'bg-slate-300/60'
            : ''}"
        onclick={() =>
            (selectedCategory =
                selectedCategory === cat.name ? null : cat.name)}
    >
        <div
            class="w-44 shrink-0 flex items-center gap-2 truncate"
            title={cat.name}
        >
            <span>{cat.emoji}</span>
            <span class="truncate">{cat.name}</span>
        </div>
        <div class="flex-1 min-w-24 bg-slate-300 h-4 relative">
            <div class="h-full {barClass}" style="width: {width}"></div>
        </div>
        <div
            class="w-28 shrink-0 text-right whitespace-nowrap"
            class:text-emerald-700={cat.amount < 0}
        >
            {money.format(cat.amount)}
        </div>
        <div
            class="w-16 shrink-0 text-right text-slate-500 whitespace-nowrap"
        >
            {percent.format(cat.share)}%
        </div>
        <div
            class="w-16 shrink-0 text-right text-slate-500 whitespace-nowrap"
        >
            {cat.count} tx
        </div>
        <div class="w-14 shrink-0 text-right text-xs text-slate-500">
            {selectedCategory === cat.name ? "[ close ]" : "[ view ]"}
        </div>
    </button>
{/snippet}

<div class="select-none w-full min-w-0 flex flex-col gap-5 text-sm">
    <div class="flex flex-wrap gap-6 items-start">
        <div>
            <p class="text-slate-500">[ ACCOUNTS ]</p>
            <div class="flex flex-wrap gap-3 mt-1">
                {#each accountArray as acc}
                    <label class="cursor-pointer hover:text-slate-500">
                        <input
                            type="checkbox"
                            value={acc.UUID}
                            class="peer hidden"
                            bind:group={selectedAccounts}
                        />
                        <span>[</span><span class="invisible peer-checked:visible"
                            >x</span
                        ><span>]</span>
                        {acc.Name}
                    </label>
                {/each}
            </div>
        </div>
        <div>
            <p class="text-slate-500">[ PERIOD ]</p>
            <div class="flex gap-2 mt-1">
                {#each periods as p}
                    <button
                        class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                        class:bg-slate-700={period === p.value}
                        class:text-slate-100={period === p.value}
                        onclick={() => (period = p.value)}
                    >
                        [ {p.label} ]
                    </button>
                {/each}
            </div>
        </div>
    </div>

    {#if rangeMonths.length > 0}
        <div>
            <div class="flex flex-wrap gap-3 items-baseline">
                <p class="text-slate-500">[ MONTHS ]</p>
                <button
                    class="text-xs cursor-pointer hover:text-slate-500"
                    onclick={() =>
                        (selectedMonths = rangeMonths.map((m) => m.key))}
                >
                    [ ALL ]
                </button>
                <button
                    class="text-xs cursor-pointer hover:text-slate-500"
                    onclick={() => (selectedMonths = [])}
                >
                    [ NONE ]
                </button>
            </div>
            <div class="flex flex-wrap gap-3 mt-1">
                {#each rangeMonths as m}
                    <label class="cursor-pointer hover:text-slate-500">
                        <input
                            type="checkbox"
                            value={m.key}
                            class="peer hidden"
                            bind:group={selectedMonths}
                        />
                        <span>[</span><span class="invisible peer-checked:visible"
                            >x</span
                        ><span>]</span>
                        {m.shortLabel}
                    </label>
                {/each}
            </div>
        </div>
    {/if}

    <div class="w-full border border-dashed"></div>

    {#if accountTransactions.length === 0}
        <p class="text-slate-500">
            {selectedAccounts.length === 0
                ? "Select an account to see spending trends."
                : "No transactions to analyse."}
        </p>
    {:else if analysisTransactions.length === 0}
        <p class="text-slate-500">
            No expenses or wages to analyse in this account selection.
        </p>
    {:else if buckets.length === 0}
        <p class="text-slate-500">
            Select at least one month to see spending trends.
        </p>
    {:else}
        <div class="grid grid-cols-2 lg:grid-cols-5 gap-3">
            {@render statCard(
                "SPENT",
                money.format(totals.spend),
                `avg ${money.format(totals.avgSpend)}/mo`,
            )}
            {@render statCard(
                "MORTGAGE",
                money.format(totals.mortgage),
                totals.spend > 0
                    ? `${percent.format((totals.mortgage / totals.spend) * 100)}% of spend`
                    : `avg ${money.format(totals.avgMortgage)}/mo`,
            )}
            {@render statCard(
                "WAGES IN",
                money.format(totals.income),
                `avg ${money.format(totals.avgIncome)}/mo`,
            )}
            {@render statCard(
                "NET",
                money.format(totals.net),
                totals.savingsRate !== null
                    ? `${percent.format(totals.savingsRate)}% of wages saved`
                    : "no wages in period",
                totals.net < 0
                    ? "text-red-600"
                    : totals.net > 0
                      ? "text-emerald-700"
                      : "",
            )}
            {@render statCard(
                "TOP SPEND",
                topSpendCategory
                    ? `${topSpendCategory.emoji} ${topSpendCategory.name}`
                    : "—",
                topSpendCategory
                    ? `${money.format(topSpendCategory.amount)} · ${percent.format(topSpendCategory.share)}% of spend`
                    : "no non-mortgage spend",
            )}
        </div>

        <section class="flex flex-col gap-2">
            <div class="flex flex-wrap gap-3 items-baseline">
                <h2 class="text-lg font-bold">[ MONTHLY TREND ]</h2>
                <p class="text-slate-500">{rangeLabel}</p>
            </div>
            <div class="flex flex-wrap gap-4 text-xs text-slate-500">
                <span>
                    <span
                        class="inline-block w-3 h-3 bg-slate-700 mr-1 align-middle"
                    ></span>
                    Spend
                </span>
                <span>
                    <span
                        class="inline-block w-3 h-3 bg-amber-500 mr-1 align-middle"
                    ></span>
                    Mortgage
                </span>
                <span>
                    <span
                        class="inline-block w-3 h-3 bg-emerald-500 mr-1 align-middle"
                    ></span>
                    Wages in
                </span>
                <span>
                    {totals.monthCount} month{totals.monthCount === 1 ? "" : "s"} ·
                    {totals.count} transactions · transfers excluded
                </span>
            </div>
            {#if totals.latest}
                <p class="text-slate-500">
                    {totals.latest.fullLabel}: spent {money.format(
                        totals.latest.spend,
                    )}{#if totals.latest.spendChange !== null}
                        ({changeLabel(totals.latest.spendChange)} vs prev.
                        month){/if} · mortgage {money.format(
                        totals.latest.mortgage,
                    )} · wages in {money.format(totals.latest.income)}
                </p>
            {/if}
            <div class="flex gap-2">
                <div
                    class="flex flex-col gap-1 w-20 shrink-0 text-right text-xs text-slate-500"
                >
                    <div class="flex flex-col justify-between h-40">
                        <span>{compactMoney.format(maxMonthValue)}</span>
                        <span>{compactMoney.format(maxMonthValue / 2)}</span>
                        <span>$0</span>
                    </div>
                    <div class="h-5"></div>
                </div>
                <div class="overflow-x-auto flex-1">
                    <div class="min-w-max">
                        <div class="relative h-40 border-b border-slate-400">
                            <div
                                class="absolute inset-x-0 top-0 border-t border-slate-300"
                            ></div>
                            <div
                                class="absolute inset-x-0 top-1/2 border-t border-slate-300"
                            ></div>
                            <div
                                class="relative flex items-end gap-3 h-full px-2"
                            >
                                {#each buckets as b}
                                    <div
                                        class="flex items-end justify-center gap-1 w-20 h-full shrink-0"
                                    >
                                        <div
                                            class="w-5 bg-slate-700 hover:bg-slate-500 shrink-0"
                                            style="height: {barHeight(
                                                b.spend - b.mortgage,
                                            )}"
                                            title="{b.fullLabel}: spend {money.format(
                                                b.spend - b.mortgage,
                                            )} (excl. mortgage), mortgage {money.format(
                                                b.mortgage,
                                            )}, wages in {money.format(
                                                b.income,
                                            )}"
                                        ></div>
                                        <div
                                            class="w-5 bg-amber-500 hover:bg-amber-400 shrink-0"
                                            style="height: {barHeight(
                                                b.mortgage,
                                            )}"
                                            title="{b.fullLabel}: mortgage {money.format(
                                                b.mortgage,
                                            )}{b.mortgage > maxMonthValue
                                                ? ' (off scale)'
                                                : ''}"
                                        ></div>
                                        <div
                                            class="w-5 bg-emerald-500 hover:bg-emerald-400 shrink-0"
                                            style="height: {barHeight(b.income)}"
                                            title="{b.fullLabel}: wages in {money.format(
                                                b.income,
                                            )}, spend {money.format(b.spend)}"
                                        ></div>
                                    </div>
                                {/each}
                            </div>
                        </div>
                        <div class="flex gap-3 px-2 pt-1">
                            {#each buckets as b}
                                <div
                                    class="w-20 shrink-0 text-center text-xs text-slate-500"
                                    title={b.fullLabel}
                                >
                                    {b.shortLabel}
                                </div>
                            {/each}
                        </div>
                    </div>
                </div>
            </div>
        </section>

        <section class="flex flex-col gap-2">
            <h2 class="text-lg font-bold">[ MONTHLY BREAKDOWN ]</h2>
            <div class="overflow-x-auto">
                <table class="w-full min-w-max text-sm">
                    <thead>
                        <tr
                            class="text-left text-slate-500 border-b border-slate-400"
                        >
                            <th class="py-1 pr-6 font-normal">[ MONTH ]</th>
                            <th class="py-1 pr-6 font-normal text-right">
                                [ IN ]
                            </th>
                            <th class="py-1 pr-6 font-normal text-right">
                                [ OUT ]
                            </th>
                            <th class="py-1 pr-6 font-normal text-right">
                                [ MORTGAGE ]
                            </th>
                            <th class="py-1 pr-6 font-normal text-right">
                                [ NET ]
                            </th>
                            <th class="py-1 pr-6 font-normal text-right">
                                [ CHANGE ]
                            </th>
                            <th class="py-1 font-normal text-right">[ TX ]</th>
                        </tr>
                    </thead>
                    <tbody>
                        {#each monthlyRows as row}
                            <tr class="border-b border-slate-300">
                                <td class="py-1 pr-6 whitespace-nowrap">
                                    {row.fullLabel}
                                </td>
                                <td
                                    class="py-1 pr-6 text-right text-emerald-700 whitespace-nowrap"
                                >
                                    {money.format(row.income)}
                                </td>
                                <td
                                    class="py-1 pr-6 text-right whitespace-nowrap"
                                >
                                    {money.format(row.spend)}
                                </td>
                                <td
                                    class="py-1 pr-6 text-right text-amber-700 whitespace-nowrap"
                                >
                                    {money.format(row.mortgage)}
                                </td>
                                <td
                                    class="py-1 pr-6 text-right font-bold whitespace-nowrap"
                                    class:text-red-600={row.net < 0}
                                    class:text-emerald-700={row.net > 0}
                                >
                                    {money.format(row.net)}
                                </td>
                                <td
                                    class="py-1 pr-6 text-right whitespace-nowrap"
                                    class:text-red-600={row.spendChange !==
                                        null && row.spendChange > 0}
                                    class:text-emerald-700={row.spendChange !==
                                        null && row.spendChange < 0}
                                >
                                    {changeLabel(row.spendChange)}
                                </td>
                                <td class="py-1 text-right whitespace-nowrap">
                                    {row.count}
                                </td>
                            </tr>
                        {/each}
                    </tbody>
                    <tfoot>
                        <tr class="border-t-2 border-slate-400 font-bold">
                            <td class="py-1 pr-6 whitespace-nowrap">
                                [ TOTAL ]
                            </td>
                            <td
                                class="py-1 pr-6 text-right text-emerald-700 whitespace-nowrap"
                            >
                                {money.format(totals.income)}
                            </td>
                            <td class="py-1 pr-6 text-right whitespace-nowrap">
                                {money.format(totals.spend)}
                            </td>
                            <td
                                class="py-1 pr-6 text-right text-amber-700 whitespace-nowrap"
                            >
                                {money.format(totals.mortgage)}
                            </td>
                            <td
                                class="py-1 pr-6 text-right whitespace-nowrap"
                                class:text-red-600={totals.net < 0}
                                class:text-emerald-700={totals.net > 0}
                            >
                                {money.format(totals.net)}
                            </td>
                            <td class="py-1 pr-6 text-right whitespace-nowrap">
                                —
                            </td>
                            <td class="py-1 text-right whitespace-nowrap">
                                {totals.count}
                            </td>
                        </tr>
                    </tfoot>
                </table>
            </div>
        </section>

        <section class="flex flex-col gap-2">
            <div class="flex flex-wrap gap-3 items-baseline">
                <h2 class="text-lg font-bold">[ SPENDING BY CATEGORY ]</h2>
                <p class="text-slate-500">
                    net of credits · click a category to see transactions
                </p>
            </div>
            {#if categoryTotals.length === 0}
                <p class="text-slate-500">No spending in this period.</p>
            {:else}
                <div class="flex flex-col gap-1">
                    {#each categoryTotals as cat}
                        {@render categoryRow(
                            cat,
                            cat.name === "Mortgage"
                                ? "bg-amber-500"
                                : "bg-slate-700",
                            categoryWidth(cat.amount),
                        )}
                    {/each}
                </div>
            {/if}
        </section>

        {#if incomeTotals.length > 0}
            <section class="flex flex-col gap-2">
                <div class="flex flex-wrap gap-3 items-baseline">
                    <h2 class="text-lg font-bold">[ INCOME BY CATEGORY ]</h2>
                    <p class="text-slate-500">
                        click a category to see transactions
                    </p>
                </div>
                <div class="flex flex-col gap-1">
                    {#each incomeTotals as cat}
                        {@render categoryRow(
                            cat,
                            "bg-emerald-500",
                            incomeCategoryWidth(cat.amount),
                        )}
                    {/each}
                </div>
            </section>
        {/if}

        {#if selectedCategory}
            {@const info = categoryInfo(selectedCategory)}
            <section class="border border-slate-400 p-3 flex flex-col gap-2">
                <div
                    class="flex flex-wrap gap-3 items-baseline justify-between"
                >
                    <p class="font-bold">
                        [ {info.emoji} {selectedCategory.toUpperCase()} ]
                        ({selectedCategoryTransactions.length} tx · net
                        {money.format(selectedCategoryTotal)})
                    </p>
                    <button
                        class="text-xs cursor-pointer hover:text-slate-500"
                        onclick={() => (selectedCategory = null)}
                    >
                        [ CLOSE ]
                    </button>
                </div>
                {#if detailError}
                    <p class="text-red-600 text-xs">{detailError}</p>
                {/if}
                {#if selectedCategoryTransactions.length === 0}
                    <p class="text-slate-500">
                        No transactions in this category for the selected period.
                    </p>
                {:else}
                    <div class="overflow-auto max-h-96">
                        <table class="w-full min-w-max text-sm">
                            <thead>
                                <tr
                                    class="text-left text-slate-500 border-b border-slate-400 sticky top-0 bg-slate-200"
                                >
                                    <th class="py-1 pr-4 font-normal">
                                        [ DATE ]
                                    </th>
                                    <th class="py-1 pr-4 font-normal">
                                        [ DETAILS ]
                                    </th>
                                    <th class="py-1 pr-4 font-normal">
                                        [ ACCOUNT ]
                                    </th>
                                    <th
                                        class="py-1 pr-4 font-normal text-right"
                                    >
                                        [ AMOUNT ]
                                    </th>
                                    <th
                                        class="py-1 pr-4 font-normal text-right"
                                    >
                                        [ CATEGORY ]
                                    </th>
                                </tr>
                            </thead>
                            <tbody>
                                {#each selectedCategoryTransactions as tx (tx.ID)}
                                    {@const txStore = storeName(tx)}
                                    <tr class="border-b border-slate-300">
                                        <td
                                            class="py-1.5 pr-4 text-xs whitespace-nowrap"
                                        >
                                            {tx.EffectiveDate.toLocaleDateString(
                                                "en-AU",
                                            )}
                                        </td>
                                        <td class="py-1.5 pr-4">
                                            <div
                                                class="flex flex-col min-w-0 max-w-md"
                                            >
                                                <p
                                                    class="truncate"
                                                    title={txStore ||
                                                        tx.Description}
                                                >
                                                    {txStore || tx.Description}
                                                </p>
                                                {#if txStore}
                                                    <p
                                                        class="text-xs text-slate-500 truncate"
                                                        title={tx.Description}
                                                    >
                                                        {tx.Description}
                                                    </p>
                                                {/if}
                                            </div>
                                        </td>
                                        <td
                                            class="py-1.5 pr-4 text-xs text-slate-500 whitespace-nowrap"
                                        >
                                            {accountName(tx)}
                                        </td>
                                        <td
                                            class="py-1.5 pr-4 text-right whitespace-nowrap tabular-nums"
                                            class:text-red-600={tx.Amount < 0}
                                            class:text-emerald-700={tx.Amount >
                                                0}
                                        >
                                            {money.format(tx.Amount)}
                                        </td>
                                        <td class="py-1.5 pr-4 text-right">
                                            <select
                                                class="border border-slate-400 bg-slate-100 px-1 py-0.5 text-xs cursor-pointer disabled:opacity-50"
                                                value={tx.Category}
                                                onchange={(e) =>
                                                    recategorise(
                                                        tx,
                                                        e.currentTarget.value,
                                                        e.currentTarget,
                                                    )}
                                                disabled={updatingID === tx.ID}
                                            >
                                                {#if tx.Category &&
                                                !categories.some(
                                                    (c) =>
                                                        c.name === tx.Category,
                                                )}
                                                    <option value={tx.Category}>
                                                        {tx.Category}
                                                    </option>
                                                {/if}
                                                <optgroup label="INCOME">
                                                    {#each incomeCategories as c}
                                                        <option value={c.name}>
                                                            {c.emoji} {c.name}
                                                        </option>
                                                    {/each}
                                                </optgroup>
                                                <optgroup label="EXPENSES">
                                                    {#each expenseCategories as c}
                                                        <option value={c.name}>
                                                            {c.emoji} {c.name}
                                                        </option>
                                                    {/each}
                                                </optgroup>
                                                {#if otherCategories.length > 0}
                                                    <optgroup label="TRANSFERS / OTHER">
                                                        {#each otherCategories as c}
                                                            <option
                                                                value={c.name}
                                                            >
                                                                {c.emoji} {c.name}
                                                            </option>
                                                        {/each}
                                                    </optgroup>
                                                {/if}
                                            </select>
                                        </td>
                                    </tr>
                                {/each}
                            </tbody>
                        </table>
                    </div>
                {/if}
            </section>
        {/if}
    {/if}
</div>
