<script lang="ts">
    import TransactionRow from "./TransactionRow.svelte";

    let {
        accountArray = $bindable(),
        transactions = $bindable(),
        categories,
    }: {
        accountArray: account[];
        transactions: transaction[];
        categories: category[];
    } = $props();
</script>

<div class="flex flex-col">
    <div>
        {#each transactions as tx}
            <TransactionRow
                {tx}
                {categories}
                acct={accountArray.find(
                    (a) => a.UUID === transactions[sortIndex].AccountUUID,
                )!.Name}
            ></TransactionRow>
        {/each}
    </div>
</div>
