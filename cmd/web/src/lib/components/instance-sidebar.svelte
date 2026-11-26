<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import Plus from "@lucide/svelte/icons/plus";
    import { resolve } from "$app/paths";
    import { page } from "$app/state";
    import { Sidebar, SidebarItem } from "#lib/components/sidebar/index.ts";
    import { listInstances } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";
    import { isOnline } from "#lib/format.ts";

    const instances = createQuery(() => ({
        queryKey: ["instances"],
        queryFn: () => listInstances(pb),
        refetchInterval: 30_000, // keep the online dots current
    }));

    // isOnline compares against the clock, so tick it even when refetched data is unchanged.
    let now = $state(Date.now());
    $effect(() => {
        const t = setInterval(() => (now = Date.now()), 30_000);
        return () => clearInterval(t);
    });
</script>

<Sidebar
    label="Instances"
    back={{ href: resolve("/(app)"), label: "Back to menu" }}
>
    {#snippet header()}Instances{/snippet}

    {#snippet actions()}
        <a
            href={resolve("/(app)/instances/new")}
            aria-label="New instance"
            title="New instance"
            class="rounded-md p-5 text-muted-foreground hover:bg-muted hover:text-foreground"
        >
            <Plus class="size-4" aria-hidden="true" />
        </a>
    {/snippet}

    {#if instances.isPending}
        <p class="p-4 text-sm text-muted-foreground">Loading…</p>
    {:else if instances.isError}
        <p role="alert" class="p-4 text-sm text-destructive">
            {instances.error.message}
        </p>
    {:else if instances.data.length === 0}
        <p class="p-4 text-sm text-muted-foreground">No instances yet.</p>
    {:else}
        {#each instances.data as i (i.id)}
            {const online = $derived(isOnline(i))}
            <SidebarItem
                href={resolve("/(app)/instances/[instance]", {
                    instance: i.id,
                })}
                current={page.params.instance === i.id}
                description={i.id}
            >
                {#snippet leading()}
                    <span
                        class={[
                            "size-2.5 shrink-0 rounded-full",
                            online ? "bg-chart-3" : "bg-muted-foreground",
                        ]}
                    ></span>
                    <span class="sr-only">
                        {online ? "Online:" : "Offline:"}
                    </span>
                {/snippet}
                {i.name}
            </SidebarItem>
        {/each}
    {/if}
</Sidebar>
