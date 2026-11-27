<script lang="ts">
    import Check from "@lucide/svelte/icons/check";
    import RefreshCw from "@lucide/svelte/icons/refresh-cw";
    import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
    import { createQuery, useQueryClient } from "@tanstack/svelte-query";
    import { listInstances, repositoryHealthNow } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";
    import { ago, formatBytes, pbDate } from "#lib/format.ts";
    import type { Repository } from "#lib/pb/types.ts";

    // Maintenance, verify and storage size, as a worker last found them: daily, or on "Check now".
    let { repository }: { repository: Repository } = $props();

    const queryClient = useQueryClient();
    const instances = createQuery(() => ({ queryKey: ["instances"], queryFn: () => listInstances(pb) }));
    const owner = $derived.by(() => {
        const id = repository.maintenanceOwner.match(/^nuggets@(.+)$/)?.[1];
        if (!id) return repository.maintenanceOwner;
        return instances.data?.find((i) => i.id === id)?.name ?? id;
    });

    // while a check runs: the healthAt it replaces, and where it runs
    let waiting = $state<{ before: string; instance: string } | null>(null);
    let error = $state("");
    $effect(() => {
        if (!waiting) return;
        // the results are written without realtime events, so poll for them
        const t = setInterval(
            () => queryClient.invalidateQueries({ queryKey: ["repositories", repository.id], exact: true }),
            10_000,
        );
        return () => clearInterval(t);
    });
    $effect(() => {
        if (waiting && repository.healthAt !== waiting.before) waiting = null;
    });

    async function checkNow() {
        error = "";
        try {
            const { instance } = await repositoryHealthNow(pb, repository.id);
            waiting = { before: repository.healthAt, instance };
        } catch (e) {
            error = (e as Error).message;
        }
    }
</script>

<section aria-live="polite" class="flex max-w-xl flex-col gap-2 rounded-md border p-4 text-sm">
    <div class="flex items-center justify-between gap-2">
        <h2 class="font-semibold">Health</h2>
        <button type="button" class="btn" disabled={!!waiting} onclick={checkNow}>
            {#if waiting}<RefreshCw class="size-4 animate-spin" aria-hidden="true" />{/if}
            {waiting ? `Checking on ${waiting.instance}…` : "Check now"}
        </button>
    </div>
    {#if error}<p role="alert" class="text-destructive">{error}</p>{/if}

    {#if !repository.healthAt}
        <p class="text-muted-foreground">
            Not checked yet. Every day at 04:30 (hub time) one of the instances backing up here runs kopia
            maintenance, which frees the space of expired snapshots, verifies the snapshots and measures the
            storage.
        </p>
    {:else}
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
            <dt class="text-muted-foreground">Checked</dt>
            <dd title={pbDate(repository.healthAt)?.toLocaleString()}>{ago(pbDate(repository.healthAt))}</dd>
            <dt class="text-muted-foreground">In storage</dt>
            <dd>
                {repository.storedSize ? formatBytes(repository.storedSize) : "—"}
                <span class="text-muted-foreground">(deduplicated, compressed)</span>
            </dd>
            <dt class="text-muted-foreground">Maintenance</dt>
            <dd>
                {#if !repository.maintenanceOwner}—
                {:else if repository.maintenanceOwner.startsWith("nuggets@")}run by {owner}
                {:else}run by <span class="font-mono">{owner}</span>
                    <span class="text-muted-foreground">(outside nuggets, on schedule)</span>
                {/if}
            </dd>
        </dl>
        {#if repository.healthError}
            <p class="flex items-center gap-2 text-destructive">
                <TriangleAlert class="size-4 shrink-0" aria-hidden="true" /> The last check found problems
            </p>
            <pre class="font-mono text-xs break-words whitespace-pre-wrap text-muted-foreground">{repository.healthError}</pre>
        {:else}
            <p class="flex items-center gap-2">
                <Check class="size-4 text-green-500" aria-hidden="true" /> Maintenance and verify passed.
            </p>
        {/if}
    {/if}
</section>
