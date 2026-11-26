<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import Plus from "@lucide/svelte/icons/plus";
    import { resolve } from "$app/paths";
    import { page } from "$app/state";
    import { Sidebar, SidebarItem } from "#lib/components/sidebar/index.ts";
    import { listRepositories } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    const repositories = createQuery(() => ({
        queryKey: ["repositories"],
        queryFn: () => listRepositories(pb),
    }));
</script>

<Sidebar label="Repositories" back={{ href: resolve("/(app)"), label: "Back to menu" }}>
    {#snippet header()}Repositories{/snippet}

    {#snippet actions()}
        <a
            href={resolve("/(app)/repositories/new")}
            aria-label="New repository"
            title="New repository"
            class="rounded-md p-5 text-muted-foreground hover:bg-muted hover:text-foreground"
        >
            <Plus class="size-4" aria-hidden="true" />
        </a>
    {/snippet}

    {#if repositories.isPending}
        <p class="p-4 text-sm text-muted-foreground">Loading…</p>
    {:else if repositories.isError}
        <p role="alert" class="p-4 text-sm text-destructive">{repositories.error.message}</p>
    {:else if repositories.data.length === 0}
        <p class="p-4 text-sm text-muted-foreground">No repositories yet.</p>
    {:else}
        {#each repositories.data as r (r.id)}
            <SidebarItem
                href={resolve("/(app)/repositories/[repository]", { repository: r.id })}
                current={page.params.repository === r.id}
            >
                {r.name}
            </SidebarItem>
        {/each}
    {/if}
</Sidebar>
