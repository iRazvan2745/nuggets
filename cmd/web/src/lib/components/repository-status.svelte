<script lang="ts">
    import Check from "@lucide/svelte/icons/check";
    import RefreshCw from "@lucide/svelte/icons/refresh-cw";
    import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
    import { createQuery, useQueryClient } from "@tanstack/svelte-query";
    import { confirm } from "@ui-sdk/svelte/alert-dialog";
    import { initRepository, repositoryStatus } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";
    import type { Repository } from "#lib/pb/types.ts";

    // Whether the storage holds a kopia repository yet, asked of a worker (the hub has no kopia).
    let { repository }: { repository: Repository } = $props();

    const queryClient = useQueryClient();
    // `updated` in the key: saving new storage settings checks again
    const key = $derived(["repositories", repository.id, "status", repository.updated]);
    const status = createQuery(() => ({
        queryKey: key,
        queryFn: () => repositoryStatus(pb, repository.id),
        retry: false,
        staleTime: 60_000,
    }));

    let initializing = $state(false);
    let initError = $state("");
    async function initialize() {
        const yes = await confirm({
            title: `Initialize "${repository.name}"?`,
            description:
                "Creates a new kopia repository in this storage, encrypted with the repository password you saved. Keep a copy of that password: without it the backups can't be restored.",
            confirmLabel: "Initialize",
        });
        if (!yes) return;
        initializing = true;
        initError = "";
        try {
            queryClient.setQueryData(key, await initRepository(pb, repository.id));
        } catch (err) {
            initError = err instanceof Error ? err.message : String(err);
        } finally {
            initializing = false;
        }
    }
</script>

<section aria-live="polite" class="flex max-w-xl flex-col gap-2 rounded-md border p-4 text-sm">
    {#if status.isPending}
        <p class="flex items-center gap-2 text-muted-foreground">
            <RefreshCw class="size-4 animate-spin" aria-hidden="true" /> Checking the storage through a worker…
        </p>
    {:else if status.isError}
        <p class="flex items-center gap-2 text-destructive">
            <TriangleAlert class="size-4 shrink-0" aria-hidden="true" /> Couldn't check the storage
        </p>
        <p class="font-mono text-xs break-words text-muted-foreground">{status.error.message}</p>
    {:else if status.data.initialized}
        <p class="flex items-center gap-2">
            <Check class="size-4 text-green-500" aria-hidden="true" /> Kopia repository found; plans can back up to it.
        </p>
    {:else}
        <p class="flex items-center gap-2">
            <TriangleAlert class="size-4 shrink-0 text-amber-500" aria-hidden="true" /> This storage has no kopia repository
            yet, so plans using it fail.
        </p>
        {#if initError}<p role="alert" class="font-mono text-xs break-words text-destructive">{initError}</p>{/if}
        <div>
            <button type="button" class="btn btn-primary" disabled={initializing} onclick={initialize}>
                {initializing ? "Initializing…" : "Initialize repository"}
            </button>
        </div>
    {/if}
    {#if !status.isPending && !(status.data && !status.data.initialized)}
        <div>
            <button type="button" class="btn" disabled={status.isFetching} onclick={() => status.refetch()}>
                Check again
            </button>
        </div>
    {/if}
</section>
