<script lang="ts">
    import { createQuery, useQueryClient } from "@tanstack/svelte-query";
    import { goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { listInstances, listRepositories } from "#lib/pb/collections.ts";
    import { fieldErrors } from "#lib/pb/errors.ts";
    import DeleteButton from "#lib/components/delete-button.svelte";
    import { pb } from "#lib/pb/superuser.ts";
    import type { Plan } from "#lib/pb/types.ts";

    // `plan` edits it; without one, creates a plan, preselecting `instance` if given.
    let { plan, instance }: { plan?: Plan; instance?: string } = $props();

    const keeps = [
        ["keepLatest", "Latest"],
        ["keepHourly", "Hourly"],
        ["keepDaily", "Daily"],
        ["keepWeekly", "Weekly"],
        ["keepMonthly", "Monthly"],
        ["keepAnnual", "Annual"],
    ] as const;
    // kopia's --compression values (mirrors migrations/1795720000_plan_paths_options.go); "" inherits.
    const compressors = [
        "zstd-fastest",
        "zstd",
        "zstd-better-compression",
        "zstd-best-compression",
        "s2-default",
        "s2-better",
        "s2-parallel-4",
        "s2-parallel-8",
        "pgzip",
        "pgzip-best-speed",
        "pgzip-best-compression",
        "gzip",
        "gzip-best-speed",
        "gzip-best-compression",
        "deflate-default",
        "deflate-best-speed",
        "deflate-best-compression",
        "lz4",
        "none",
    ];
    const lines = (s: string) =>
        s
            .split("\n")
            .map((l) => l.trim())
            .filter(Boolean);

    // svelte-ignore state_referenced_locally (the form owns its copy once opened)
    let form = $state({
        name: plan?.name ?? "",
        schedule: plan?.schedule ?? "0 3 * * *",
        compression: plan?.compression ?? "",
        ignoreFileErrors: plan?.ignoreFileErrors ?? false,
        ignoreDirErrors: plan?.ignoreDirErrors ?? false,
        oneFileSystem: plan?.oneFileSystem ?? false,
        beforeCommand: plan?.beforeCommand ?? "",
        afterCommand: plan?.afterCommand ?? "",
        repository: plan?.repository ?? "",
        instances: plan?.instances ?? (instance ? [instance] : []),
        keepLatest: plan?.keepLatest ?? 0,
        keepHourly: plan?.keepHourly ?? 0,
        keepDaily: plan?.keepDaily ?? 0,
        keepWeekly: plan?.keepWeekly ?? 0,
        keepMonthly: plan?.keepMonthly ?? 0,
        keepAnnual: plan?.keepAnnual ?? 0,
    });
    // Lists are edited one per line, then split on save.
    // svelte-ignore state_referenced_locally
    let pathsText = $state((plan?.paths ?? []).join("\n"));
    // svelte-ignore state_referenced_locally
    let ignoreText = $state((plan?.ignore ?? []).join("\n"));
    // svelte-ignore state_referenced_locally
    const advancedInUse = !!(
        plan &&
        (plan.ignore?.length ||
            plan.compression ||
            plan.ignoreFileErrors ||
            plan.ignoreDirErrors ||
            plan.oneFileSystem ||
            plan.beforeCommand ||
            plan.afterCommand)
    );
    let errors = $state<Record<string, string>>({});
    let saving = $state(false);

    const instances = createQuery(() => ({
        queryKey: ["instances"],
        queryFn: () => listInstances(pb),
    }));
    const repositories = createQuery(() => ({
        queryKey: ["repositories"],
        queryFn: () => listRepositories(pb),
    }));
    const queryClient = useQueryClient();

    async function submit(e: SubmitEvent) {
        e.preventDefault();
        saving = true;
        errors = {};
        try {
            const data = {
                ...form,
                paths: lines(pathsText),
                ignore: lines(ignoreText),
            };
            const saved = plan
                ? await pb.collection("plans").update(plan.id, data)
                : await pb.collection("plans").create(data);
            await queryClient.invalidateQueries({ queryKey: ["plans"] });
            await queryClient.invalidateQueries({ queryKey: ["runs"] });
            await goto(resolve("/(app)/plans/[plan]", { plan: saved.id }));
        } catch (err) {
            errors = fieldErrors(err);
        } finally {
            saving = false;
        }
    }
</script>

{#snippet error(field: string)}
    {#if errors[field]}<p role="alert" class="text-xs text-destructive">
            {errors[field]}
        </p>{/if}
{/snippet}

<form onsubmit={submit} class="form flex max-w-xl flex-col gap-5 text-sm">
    <label class="field">
        <span>Name</span>
        <input required bind:value={form.name} aria-invalid={!!errors.name} />
        {@render error("name")}
    </label>

    <label class="field">
        <span>
            Paths <span class="text-muted-foreground">(one per line)</span>
        </span>
        <textarea
            required
            rows="3"
            bind:value={pathsText}
            placeholder={"/home/me\n/etc"}
            class="font-mono"
            aria-invalid={!!errors.paths}></textarea>
        {@render error("paths")}
    </label>

    <label class="field">
        <span>Schedule <span class="text-muted-foreground">(cron)</span></span>
        <input
            required
            bind:value={form.schedule}
            class="font-mono"
            aria-invalid={!!errors.schedule}
        />
        {@render error("schedule")}
    </label>

    <label class="field">
        <span>Repository</span>
        <select
            required
            bind:value={form.repository}
            aria-invalid={!!errors.repository}
        >
            <option value="" disabled>Choose a repository</option>
            {#each repositories.data ?? [] as r (r.id)}
                <option value={r.id}>{r.name}</option>
            {/each}
        </select>
        {#if repositories.isError}<p
                role="alert"
                class="text-xs text-destructive"
            >
                {repositories.error.message}
            </p>{/if}
        {@render error("repository")}
    </label>

    <fieldset class="field">
        <legend class="mb-1.5">Runs on</legend>
        {#if instances.isError}
            <p role="alert" class="text-xs text-destructive">
                {instances.error.message}
            </p>
        {/if}
        <div class="flex flex-wrap gap-x-5 gap-y-2">
            {#each instances.data ?? [] as i (i.id)}
                <label class="flex items-center gap-2">
                    <input
                        type="checkbox"
                        value={i.id}
                        bind:group={form.instances}
                    />
                    {i.name}
                </label>
            {/each}
        </div>
        {@render error("instances")}
    </fieldset>

    <fieldset class="field">
        <legend class="mb-1.5">
            Keep snapshots <span class="text-muted-foreground">
                (0 = kopia default)
            </span>
        </legend>
        <div class="grid grid-cols-3 gap-3 sm:grid-cols-6">
            {#each keeps as [key, label] (key)}
                <label class="field">
                    <span class="text-xs text-muted-foreground">{label}</span>
                    <input
                        type="number"
                        min="0"
                        step="1"
                        bind:value={form[key]}
                        class="font-mono"
                    />
                    {@render error(key)}
                </label>
            {/each}
        </div>
    </fieldset>

    <details open={advancedInUse} class="flex flex-col gap-5 rounded-md">
        <summary class="cursor-pointer select-none">
            Advanced <span class="text-muted-foreground">(kopia policy)</span>
        </summary>

        <div class="mt-4 flex flex-col gap-5">
            <label class="field">
                <span>
                    Ignore <span class="text-muted-foreground">
                        (glob patterns, one per line)
                    </span>
                </span>
                <textarea
                    rows="3"
                    bind:value={ignoreText}
                    placeholder={"node_modules\n*.tmp\n.cache"}
                    class="font-mono"
                    aria-invalid={!!errors.ignore}></textarea>
                {@render error("ignore")}
            </label>

            <label class="field">
                <span>Compression</span>
                <select
                    bind:value={form.compression}
                    aria-invalid={!!errors.compression}
                >
                    <option value="">kopia default</option>
                    {#each compressors as c (c)}
                        <option value={c}>{c}</option>
                    {/each}
                </select>
                {@render error("compression")}
            </label>

            <fieldset class="field">
                <legend class="mb-1.5">Errors and filesystems</legend>
                <label class="flex items-center gap-2">
                    <input
                        type="checkbox"
                        bind:checked={form.ignoreFileErrors}
                    />
                    Skip unreadable files instead of failing
                </label>
                <label class="flex items-center gap-2">
                    <input
                        type="checkbox"
                        bind:checked={form.ignoreDirErrors}
                    />
                    Skip unreadable directories instead of failing
                </label>
                <label class="flex items-center gap-2">
                    <input type="checkbox" bind:checked={form.oneFileSystem} />
                    Stay on one filesystem (don't cross mount points)
                </label>
            </fieldset>

            <fieldset class="field">
                <legend class="mb-1.5">Commands</legend>
                <p class="text-xs text-muted-foreground">
                    Run with <code>sh -c</code> once per run, as the worker's
                    user, with a 5 minute limit. A failing before command skips
                    the snapshots; the after command always runs. Workers only
                    run these when started with
                    <code>ALLOW_COMMANDS=true</code>, otherwise the run fails.
                </p>
                <label class="field">
                    <span class="text-xs text-muted-foreground">Before</span>
                    <input
                        bind:value={form.beforeCommand}
                        placeholder="pg_dump mydb > /var/backups/mydb.sql"
                        class="font-mono"
                        aria-invalid={!!errors.beforeCommand}
                    />
                    {@render error("beforeCommand")}
                </label>
                <label class="field">
                    <span class="text-xs text-muted-foreground">After</span>
                    <input
                        bind:value={form.afterCommand}
                        placeholder="rm /var/backups/mydb.sql"
                        class="font-mono"
                        aria-invalid={!!errors.afterCommand}
                    />
                    {@render error("afterCommand")}
                </label>
            </fieldset>
        </div>
    </details>

    {@render error("form")}

    <div class="flex flex-wrap gap-2">
        <button
            type="submit"
            disabled={saving || !form.instances.length}
            class="btn btn-primary"
        >
            {saving ? "Saving…" : plan ? "Save" : "Create plan"}
        </button>
        <a
            href={plan
                ? resolve("/(app)/plans/[plan]", { plan: plan.id })
                : instance
                  ? resolve("/(app)/instances/[instance]", { instance })
                  : resolve("/(app)/plans")}
            class="btn"
        >
            Cancel
        </a>
        {#if plan}
            <DeleteButton
                collection="plans"
                id={plan.id}
                title={`Delete plan "${plan.name}"?`}
                description="Its run history goes too. Snapshots already in the repository are kept."
                then={resolve("/(app)/plans")}
            />
        {/if}
    </div>
</form>

