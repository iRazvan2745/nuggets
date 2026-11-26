<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { listPlans } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    // Same key as the sidebar, so this shares its request and cache.
    const plans = createQuery(() => ({
        queryKey: ["plans", {}],
        queryFn: () => listPlans(pb),
    }));

    $effect(() => {
        const first = plans.data?.[0];
        if (first) void goto(resolve("/(app)/plans/[plan]", { plan: first.id }), { replaceState: true });
    });
</script>

{#if plans.data?.length === 0}
    <main class="flex-1 p-6 text-muted-foreground">
        No plans yet. <a href={resolve("/(app)/plans/new")} class="underline">Create one</a>.
    </main>
{/if}
