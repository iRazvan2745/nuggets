<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { page } from "$app/state";
    import { resolve } from "$app/paths";
    import RunHistory from "#lib/components/run-history.svelte";
    import { getPlan } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";

    const id = $derived(page.params.plan ?? "");

    const plan = createQuery(() => ({
        queryKey: ["plans", id],
        queryFn: () => getPlan(pb, id),
    }));
</script>

<main class="flex min-w-0 flex-1 flex-col gap-8 p-6">
    {#if plan.isPending}
        <p class="text-muted-foreground">Loading…</p>
    {:else if plan.isError}
        <p role="alert" class="text-destructive">{plan.error.message}</p>
    {:else}
        {@const p = plan.data}
        <header class="flex items-start justify-between gap-4">
            <div>
                <h1 class="text-xl font-semibold">{p.name}</h1>
                <p class="text-sm text-muted-foreground">
                    <span class="font-mono">{p.paths.join(", ")}</span> → {p.expand?.repository?.name ?? p.repository}
                    · <span class="font-mono">{p.schedule}</span>
                </p>
                <p class="text-sm text-muted-foreground">
                    Runs on
                    {#each p.expand?.instances ?? [] as i, n (i.id)}
                        {n ? ", " : ""}<a
                            href={resolve("/(app)/instances/[instance]", { instance: i.id })}
                            class="text-foreground hover:underline">{i.name}</a
                        >
                    {/each}
                </p>
            </div>
            <a
                href={resolve("/(app)/plans/[plan]/edit", { plan: id })}
                class="rounded-md border px-3.5 py-1.5 text-sm hover:bg-muted">Edit</a
            >
        </header>

        <RunHistory filter={{ plan: id }} />
    {/if}
</main>
