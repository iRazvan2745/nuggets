<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import Plus from "@lucide/svelte/icons/plus";
    import { resolve } from "$app/paths";
    import { page } from "$app/state";
    import { Sidebar, SidebarItem } from "#lib/components/sidebar/index.ts";
    import { listPlans } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    const plans = createQuery(() => ({
        queryKey: ["plans", {}],
        queryFn: () => listPlans(pb),
    }));
</script>

<Sidebar
    label="Plans"
    back={{ href: resolve("/(app)"), label: "Back to menu" }}
>
    {#snippet header()}Plans{/snippet}

    {#if plans.isPending}
        <p class="p-4 text-sm text-muted-foreground">Loading…</p>
    {:else if plans.isError}
        <p role="alert" class="p-4 text-sm text-destructive">
            {plans.error.message}
        </p>
    {:else if plans.data.length === 0}
        <p class="p-4 text-sm text-muted-foreground">No plans yet.</p>
    {:else}
        {#each plans.data as p (p.id)}
            <!-- Names repeat across machines ("volumes" on three), so show where each runs. -->
            <SidebarItem
                href={resolve("/(app)/plans/[plan]", { plan: p.id })}
                current={page.params.plan === p.id}
                description={(p.paused ? "Paused · " : "") +
                    (p.expand?.instances ?? []).map((i) => i.name).join(", ")}
            >
                {p.name}
            </SidebarItem>
        {/each}
    {/if}

    {#snippet actions()}
        <a
            href={resolve("/(app)/plans/new")}
            aria-label="New plan"
            title="New plan"
            class="rounded-md p-5 text-muted-foreground hover:bg-muted hover:text-foreground"
        >
            <Plus class="size-4" aria-hidden="true" />
        </a>
    {/snippet}
</Sidebar>
