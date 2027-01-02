<script lang="ts">
    import {
        deleteAccount,
        updateAccounts,
        type account,
    } from "../../../types/account";

    let { accountArray = $bindable() }: { accountArray: account[] } = $props();

    async function handleAccountsChange() {
        accountArray = await updateAccounts(accountArray);
    }

    async function removeAccount(uuid: string) {
        accountArray = await deleteAccount(uuid);
    }
</script>

<div class="border border-dashed my-5"></div>
<div class="mx-auto w-fit grid grid-cols-2 gap-3">
    <h3 class="text-right">[ ACCOUNTS ] :</h3>
    <div class=" flex flex-col gap-2">
        {#each accountArray as a, i}
            <div>
                [ <input
                    class="text-slate-500"
                    type="text"
                    value={a.Name}
                    onchange={async (e: Event) => {
                        const input = e.target as HTMLInputElement;
                        if (input.value == "") {
                            if (!confirm(`Delete ${a.Name} and its transactions?`)) {
                                input.value = a.Name;
                                return;
                            }
                            await removeAccount(a.UUID);
                            return;
                        }
                        accountArray[i].Name = input.value;
                        await handleAccountsChange();
                    }}
                /> ]
            </div>
        {/each}
        <div>
            [ <input
                class="text-slate-500"
                type="text"
                placeholder="new account"
                onchange={async (e: Event) => {
                    const input = e.target as HTMLInputElement;
                    if (input.value == "") {
                        return;
                    }
                    accountArray.push({ Name: input.value, UUID: "" });
                    await handleAccountsChange();
                    input.value = "";
                }}
            /> ]
        </div>
    </div>
</div>
