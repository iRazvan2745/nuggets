<script lang="ts">
    import { useQueryClient } from "@tanstack/svelte-query";
    import { goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { fieldErrors } from "#lib/pb/errors.ts";
    import DeleteButton from "#lib/components/delete-button.svelte";
    import { pb } from "#lib/pb/superuser.ts";
    import type { Repository } from "#lib/pb/types.ts";

    // `repository` edits it; without one, creates a repository.
    let { repository }: { repository?: Repository } = $props();

    // svelte-ignore state_referenced_locally (the form owns its copy once opened)
    let name = $state(repository?.name ?? "");
    // The token holds the repository password, so it's never put back on screen; blank keeps it.
    let connectToken = $state("");
    let errors = $state<Record<string, string>>({});
    let saving = $state(false);
    const queryClient = useQueryClient();

    async function submit(e: SubmitEvent) {
        e.preventDefault();
        saving = true;
        errors = {};
        try {
            const data = connectToken.trim() ? { name, connectToken: connectToken.trim() } : { name };
            const saved = repository
                ? await pb.collection("repositories").update(repository.id, data)
                : await pb.collection("repositories").create(data);
            await queryClient.invalidateQueries({ queryKey: ["repositories"] });
            // plans expand their repository's name
            await queryClient.invalidateQueries({ queryKey: ["plans"] });
            connectToken = "";
            await goto(resolve("/(app)/repositories/[repository]", { repository: saved.id }));
        } catch (err) {
            errors = fieldErrors(err);
        } finally {
            saving = false;
        }
    }
</script>

<form onsubmit={submit} class="form flex max-w-xl flex-col gap-5 text-sm">
    <label class="field">
        <span>Name</span>
        <input required bind:value={name} aria-invalid={!!errors.name} />
        {#if errors.name}<p role="alert" class="text-xs text-destructive">{errors.name}</p>{/if}
    </label>

    <label class="field">
        <span>Connect token</span>
        <span class="text-xs text-muted-foreground">
            The token from <code>kopia repository status -t -s</code>, run where the repository is connected. It
            includes the repository password.{repository ? " Leave blank to keep the current one." : ""}
        </span>
        <textarea
            required={!repository}
            rows="4"
            bind:value={connectToken}
            autocomplete="off"
            spellcheck="false"
            class="font-mono text-xs"
            aria-invalid={!!errors.connectToken}
        ></textarea>
        {#if errors.connectToken}<p role="alert" class="text-xs text-destructive">{errors.connectToken}</p>{/if}
    </label>

    {#if errors.form}<p role="alert" class="text-xs text-destructive">{errors.form}</p>{/if}

    <div class="flex flex-wrap gap-2">
        <button type="submit" disabled={saving} class="btn btn-primary">
            {saving ? "Saving…" : repository ? "Save" : "Create repository"}
        </button>
        {#if !repository}
            <a href={resolve("/(app)/repositories")} class="btn">Cancel</a>
        {:else}
            <!-- The hub refuses while any plan still uses it ("required relation reference"). -->
            <DeleteButton
                collection="repositories"
                id={repository.id}
                title={`Remove repository "${repository.name}"?`}
                description="Nuggets forgets it; the kopia repository and its snapshots are not touched. Plans that still use it have to be moved or deleted first."
                then={resolve("/(app)/repositories")}
            />
        {/if}
    </div>
</form>
