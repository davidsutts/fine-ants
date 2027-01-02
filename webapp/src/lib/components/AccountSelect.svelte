<script lang="ts">
    import { type account } from "../../../types/account";

    let {
        accountArray,
        onselect,
        oncancel,
    }: {
        accountArray: account[];
        onselect: (uuid: string) => void;
        oncancel: () => void;
    } = $props();
</script>

<div class="w-fit mx-auto flex flex-col items-center">
    <h1>Choose an Account:</h1>
    {#if accountArray.length === 0}
        <p>No accounts available. Create an account in Settings first.</p>
    {/if}
    <div class="justify-left flex flex-col">
        {#each accountArray as a (a.UUID)}
            <button
                type="button"
                class="cursor-pointer hover:text-slate-500"
                onclick={() => onselect(a.UUID)}
            >
                [ {a.Name} ]
            </button>
        {/each}
    </div>
    <button
        type="button"
        class="cursor-pointer hover:text-slate-500"
        onclick={oncancel}
    >
        [ CANCEL ]
    </button>
</div>
