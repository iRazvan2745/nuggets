<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { page } from "$app/state";
    import RepositoryForm from "#lib/components/repository-form.svelte";
    import RepositoryHealth from "#lib/components/repository-health.svelte";
    import RepositoryStatus from "#lib/components/repository-status.svelte";
    import { getRepository } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    const id = $derived(page.params.repository ?? "");
    const repository = createQuery(() => ({
        queryKey: ["repositories", id],
        queryFn: () => getRepository(pb, id),
    }));
</script>

<!-- A repository page: whether the storage is initialized, its health, then its settings. -->
<main class="flex min-w-0 flex-1 flex-col gap-6 p-6">
    {#if repository.isPending}
        <p class="text-muted-foreground">Loading…</p>
    {:else if repository.isError}
        <p role="alert" class="text-destructive">{repository.error.message}</p>
    {:else}
        <h1 class="text-xl font-semibold">{repository.data.name}</h1>
        {#key repository.data.id}
            <RepositoryStatus repository={repository.data} />
            <RepositoryHealth repository={repository.data} />
            <RepositoryForm repository={repository.data} />
        {/key}
    {/if}
</main>
