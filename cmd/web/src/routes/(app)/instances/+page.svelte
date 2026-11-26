<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { listInstances } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    // Same key as the sidebar, so this shares its request and cache.
    const instances = createQuery(() => ({
        queryKey: ["instances"],
        queryFn: () => listInstances(pb),
    }));

    $effect(() => {
        const first = instances.data?.[0];
        if (first) {
            void goto(resolve("/(app)/instances/[instance]", { instance: first.id }), {
                replaceState: true,
            });
        }
    });
</script>

{#if instances.data?.length === 0}
    <main class="flex-1 p-6 text-muted-foreground">No instances yet.</main>
{/if}
