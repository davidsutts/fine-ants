<script lang="ts">
    import type { account } from "../../../types/account";
    import type { category } from "../../../types/category";
    import type { store, transaction } from "../../../types/transaction";
    import TransactionRow from "./TransactionRow.svelte";

    let {
        accountArray = $bindable(),
        transactions = $bindable(),
        categories,
        stores,
        onRefresh,
    }: {
        accountArray: account[];
        transactions: transaction[];
        categories: category[];
        stores: store[];
        onRefresh: () => void;
    } = $props();
</script>

<div class="flex flex-col">
    <div>
        {#each transactions as tx}
            <TransactionRow
                {tx}
                {categories}
                {stores}
                {transactions}
                {onRefresh}
                acct={accountArray.find((a) => a.UUID === tx.AccountUUID)?.Name ??
                    ""}
            ></TransactionRow>
        {/each}
    </div>
</div>
