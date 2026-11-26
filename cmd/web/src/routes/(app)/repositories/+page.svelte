<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { listRepositories } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    // Same key as the sidebar, so this shares its request and cache.
    const repositories = createQuery(() => ({
        queryKey: ["repositories"],
        queryFn: () => listRepositories(pb),
    }));

    $effect(() => {
        const first = repositories.data?.[0];
        if (first) void goto(resolve("/(app)/repositories/[repository]", { repository: first.id }), { replaceState: true });
    });
</script>

{#if repositories.data?.length === 0}
    <main class="flex-1 p-6 text-muted-foreground">
        No repositories yet. <a href={resolve("/(app)/repositories/new")} class="underline">Create one</a>.
    </main>
{/if}
