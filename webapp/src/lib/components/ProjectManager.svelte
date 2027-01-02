<script lang="ts">
    import type { category } from "../../../types/category";
    import {
        type project,
        createProject,
        updateProject,
        deleteProject,
    } from "../../../types/transaction";

    let {
        categories,
        projects = $bindable(),
        onRefresh,
    }: {
        categories: category[];
        projects: project[];
        onRefresh: () => void;
    } = $props();

    let showCreate = $state(false);
    let editingProject = $state<project | null>(null);
    let error = $state("");

    // Form fields
    let formName = $state("");
    let formDescription = $state("");
    let formCategory = $state("");

    const expenseCategories = $derived(
        categories.filter((c) => c.kind === "expense"),
    );
    const incomeCategories = $derived(
        categories.filter((c) => c.kind === "income"),
    );

    function startCreate() {
        editingProject = null;
        formName = "";
        formDescription = "";
        formCategory = "";
        showCreate = true;
        error = "";
    }

    function startEdit(p: project) {
        editingProject = p;
        formName = p.Name;
        formDescription = p.Description;
        formCategory = p.Category;
        showCreate = true;
        error = "";
    }

    function cancelEdit() {
        showCreate = false;
        editingProject = null;
        error = "";
    }

    async function saveProject() {
        error = "";
        if (!formName.trim()) {
            error = "Project name is required";
            return;
        }
        try {
            if (editingProject) {
                await updateProject(
                    editingProject.ID,
                    formName,
                    formDescription,
                    formCategory,
                );
            } else {
                await createProject(formName, formDescription, formCategory);
            }
            showCreate = false;
            editingProject = null;
            onRefresh();
        } catch (e) {
            error = String(e);
        }
    }

    async function removeProject(p: project) {
        if (
            !confirm(
                `Delete project "${p.Name}"? Transactions will be unassigned.`,
            )
        ) {
            return;
        }
        error = "";
        try {
            await deleteProject(p.ID);
            onRefresh();
        } catch (e) {
            error = String(e);
        }
    }
</script>

<div class="flex flex-col gap-4 w-full">
    <div class="flex justify-between items-center">
        <h2 class="text-xl font-bold">[ PROJECTS ]</h2>
        <button
            class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
            onclick={startCreate}
        >
            [ + NEW PROJECT ]
        </button>
    </div>

    <p class="text-slate-500 text-sm">
        Group related transactions together (e.g. selling a car, electricity
        bills).
    </p>

    {#if error}
        <p class="text-red-600 text-sm">{error}</p>
    {/if}

    {#if showCreate}
        <div class="border border-slate-400 p-4 flex flex-col gap-3">
            <h3 class="font-bold">
                {editingProject ? "EDIT PROJECT" : "NEW PROJECT"}
            </h3>
            <label class="flex flex-col gap-1">
                <span class="text-sm text-slate-500">Name *</span>
                <input
                    type="text"
                    class="border border-slate-400 bg-slate-100 p-1"
                    bind:value={formName}
                    placeholder="e.g. Car Sale 2024"
                />
            </label>
            <label class="flex flex-col gap-1">
                <span class="text-sm text-slate-500">Description</span>
                <textarea
                    class="border border-slate-400 bg-slate-100 p-1"
                    bind:value={formDescription}
                    placeholder="Optional description..."
                    rows="2"
                ></textarea>
            </label>
            <label class="flex flex-col gap-1">
                <span class="text-sm text-slate-500"
                    >Default Category (optional)</span
                >
                <select
                    class="border border-slate-400 bg-slate-100 p-1"
                    bind:value={formCategory}
                >
                    <option value="">-- none --</option>
                    <optgroup label="INCOME">
                        {#each incomeCategories as c}
                            <option value={c.name}
                                >{c.emoji} {c.name}</option
                            >
                        {/each}
                    </optgroup>
                    <optgroup label="EXPENSES">
                        {#each expenseCategories as c}
                            <option value={c.name}
                                >{c.emoji} {c.name}</option
                            >
                        {/each}
                    </optgroup>
                </select>
            </label>
            <div class="flex gap-2">
                <button
                    class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                    onclick={saveProject}
                >
                    [ SAVE ]
                </button>
                <button
                    class="border border-slate-500 px-2 cursor-pointer hover:text-slate-500"
                    onclick={cancelEdit}
                >
                    [ CANCEL ]
                </button>
            </div>
        </div>
    {/if}

    <div class="flex flex-col gap-2">
        {#if projects.length === 0}
            <p class="text-slate-500 text-sm">No projects yet.</p>
        {:else}
            {#each projects as p}
                <div
                    class="border border-slate-300 p-3 flex justify-between items-start"
                >
                    <div class="flex flex-col gap-1">
                        <p class="font-bold">{p.Name}</p>
                        {#if p.Description}
                            <p class="text-slate-500 text-sm">
                                {p.Description}
                            </p>
                        {/if}
                        {#if p.Category}
                            <p class="text-xs text-slate-500">
                                Default: {p.Category}
                            </p>
                        {/if}
                    </div>
                    <div class="flex gap-2">
                        <button
                            class="text-xs border border-slate-400 px-1 cursor-pointer hover:text-slate-500"
                            onclick={() => startEdit(p)}
                        >
                            [ edit ]
                        </button>
                        <button
                            class="text-xs border border-red-400 text-red-600 px-1 cursor-pointer hover:bg-red-100"
                            onclick={() => removeProject(p)}
                        >
                            [ delete ]
                        </button>
                    </div>
                </div>
            {/each}
        {/if}
    </div>
</div>
