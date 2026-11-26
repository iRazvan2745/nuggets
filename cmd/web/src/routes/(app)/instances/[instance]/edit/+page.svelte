<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { page } from "$app/state";
    import InstanceForm from "#lib/components/instance-form.svelte";
    import { getInstance } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    const id = $derived(page.params.instance ?? "");
    const instance = createQuery(() => ({ queryKey: ["instances", id], queryFn: () => getInstance(pb, id) }));
</script>

<main class="flex min-w-0 flex-1 flex-col gap-6 p-6">
    {#if instance.isPending}
        <p class="text-muted-foreground">Loading…</p>
    {:else if instance.isError}
        <p role="alert" class="text-destructive">{instance.error.message}</p>
    {:else}
        <h1 class="text-xl font-semibold">Edit {instance.data.name}</h1>
        {#key instance.data.id}
            <InstanceForm instance={instance.data} />
        {/key}
    {/if}
</main>
