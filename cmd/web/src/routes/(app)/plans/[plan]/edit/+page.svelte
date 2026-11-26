<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { page } from "$app/state";
    import PlanForm from "#lib/components/plan-form.svelte";
    import { getPlan } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    const id = $derived(page.params.plan ?? "");
    const plan = createQuery(() => ({ queryKey: ["plans", id], queryFn: () => getPlan(pb, id) }));
</script>

<main class="flex min-w-0 flex-1 flex-col gap-6 p-6">
    {#if plan.isPending}
        <p class="text-muted-foreground">Loading…</p>
    {:else if plan.isError}
        <p role="alert" class="text-destructive">{plan.error.message}</p>
    {:else}
        <h1 class="text-xl font-semibold">Edit {plan.data.name}</h1>
        {#key plan.data.id}
            <PlanForm plan={plan.data} />
        {/key}
    {/if}
</main>
