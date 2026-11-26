<script lang="ts">
    import { useQueryClient } from "@tanstack/svelte-query";
    import { confirm } from "@ui-sdk/svelte/alert-dialog";
    import { goto } from "$app/navigation";
    import { fieldErrors } from "#lib/pb/errors.ts";
    import { pb } from "#lib/pb/superuser.ts";

    // `description` spells out what else goes with the record (PocketBase cascades runs and plans).
    let {
        collection,
        id,
        title,
        description,
        then,
    }: {
        collection: "instances" | "plans" | "repositories";
        id: string;
        title: string;
        description: string;
        then: string;
    } = $props();

    let error = $state("");
    let deleting = $state(false);
    const queryClient = useQueryClient();

    async function remove() {
        if (!(await confirm({ title, description, confirmLabel: "Delete" }))) return;
        deleting = true;
        error = "";
        try {
            await pb.collection(collection).delete(id);
            // every caller passes a resolve()d path
            // eslint-disable-next-line svelte/no-navigation-without-resolve
            await goto(then);
            // Cascades touch other collections, so refresh everything.
            await queryClient.invalidateQueries();
        } catch (err) {
            error = Object.values(fieldErrors(err)).join(" ");
        } finally {
            deleting = false;
        }
    }
</script>

<button type="button" onclick={remove} disabled={deleting} class="btn btn-danger ml-auto">
    {deleting ? "Deleting…" : "Delete"}
</button>
{#if error}<p role="alert" class="basis-full text-xs text-destructive">{error}</p>{/if}
