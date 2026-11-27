<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import {
        areaY,
        defineChart,
        dot,
        lineY,
        type ChartFocusStrategy,
        type ChartPoint,
        type ChartValue,
    } from "@tanstack/charts";
    import { crosshair } from "@tanstack/charts/crosshair";
    import { Chart } from "@tanstack/charts/svelte";
    import { scaleLinear } from "@tanstack/charts/scales/linear";
    import { scalePoint } from "@tanstack/charts/scales/point";
    import { scaleUtc } from "@tanstack/charts/scales/time";
    import { tooltip } from "@tanstack/charts/tooltip";
    import { resolve } from "$app/paths";
    import { listRuns } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";
    import { duration, formatBytes, formatDelta, pbDate } from "#lib/format.ts";
    import { changedFiles, isActive, sizeDelta } from "#lib/overview.ts";
    import RunProgress from "./run-progress.svelte";

    let {
        filter,
        table = true,
    }: { filter: { instance?: string; plan?: string }; table?: boolean } =
        $props();

    const runs = createQuery(() => ({
        queryKey: ["runs", filter],
        // shortcut: newest 1000 runs (PocketBase's per-page cap) feed the charts and table; paginate when history matters
        queryFn: () => listRuns(pb, { ...filter, perPage: 1000 }),
        refetchInterval: 60_000, // realtime updates (see the app layout) do the rest
    }));

    // Oldest first so lines draw left to right.
    // Charts and counts are about finished runs; pending and running ones only head the table.
    const active = $derived((runs.data?.items ?? []).filter(isActive));
    // running rows show their elapsed time
    let now = $state(Date.now());
    $effect(() => {
        if (!active.length) return;
        const t = setInterval(() => (now = Date.now()), 1000);
        return () => clearInterval(t);
    });
    const rows = $derived(
        (runs.data?.items ?? [])
            .filter((r) => !isActive(r))
            .map((r) => ({
                ...r,
                at: pbDate(r.startedAt) ?? new Date(0),
                // One series per plan; on a plan page, one per instance running it;
                // unfiltered, per plan × instance, since plan names repeat across instances.
                series: filter.plan
                    ? (r.expand?.instance?.name ?? r.instance)
                    : filter.instance
                      ? (r.expand?.plan?.name ?? r.plan)
                      : `${r.expand?.plan?.name ?? r.plan} @ ${r.expand?.instance?.name ?? r.instance}`,
            }))
            .reverse(),
    );
    const newest = $derived(rows.toReversed());
    // Failed and pre-stats runs report size 0; leave them out of the usage line.
    const sized = $derived(
        rows.filter((r) => r.status === "success" && r.size > 0),
    );
    type Row = (typeof rows)[number];
    const seriesNames = $derived([...new Set(rows.map((r) => r.series))]);

    // PlanetScale-style chrome: dashed hairline grid, no axis lines or tick stubs.
    const grid = { strokeDasharray: "2 4", strokeOpacity: 0.25 };
    const ticks = { size: 0, padding: 8 };
    const dayFmt = new Intl.DateTimeFormat(undefined, {
        month: "short",
        day: "numeric",
    });
    const stampFmt = new Intl.DateTimeFormat(undefined, {
        dateStyle: "medium",
        timeStyle: "short",
    });
    // Series run at different times, so a hover lists every series' latest size up to then, plus the total.
    function sizesAt(t: Date, active?: string) {
        const rows = sizedSeries.flatMap((name, i) => {
            const last = sized.findLast((r) => r.series === name && r.at <= t);
            // same color mapping as the legend
            return last
                ? [
                      {
                          label: name,
                          size: last.size,
                          color: `var(--ts-chart-${(i % 6) + 1})`,
                      },
                  ]
                : [];
        });
        return [
            ...rows.map(({ size, ...r }) => ({
                ...r,
                value: formatBytes(size),
                active: r.label === active,
            })),
            {
                label: "Total",
                value: formatBytes(rows.reduce((a, r) => a + r.size, 0)),
            },
        ];
    }
    const statusColors = ["#27b648", "#d92038"]; // --chart-3, --destructive
    // The presets favour whatever shape is under the cursor, and the biggest series' area covers
    // the lines below it. Instead: each series' latest point left of the cursor, nearest vertically.
    const focusSeries = <
        T,
        X extends ChartValue,
        Y extends ChartValue,
    >(): ChartFocusStrategy<T, X, Y> => {
        type P = ChartPoint<T, X, Y>;
        const nearest = (ps: readonly P[], d: (p: P) => number) =>
            [...ps].sort((a, b) => d(a) - d(b)).slice(0, 1);
        return {
            resolve: (points, { x, y }) => {
                const last: Record<string, P> = {};
                for (const p of points)
                    if (p.x <= x && p.x >= (last[p.groupLabel]?.x ?? -Infinity))
                        last[p.groupLabel] = p;
                const lines = Object.values(last);
                return lines.length
                    ? nearest(lines, (p) => Math.abs(p.y - y))
                    : nearest(points, (p) => Math.hypot(p.x - x, p.y - y)); // left of every point
            },
            group: (_, { point }) => [point],
            navigation: (points) => points,
        };
    };
    const shortFmt = new Intl.DateTimeFormat(undefined, {
        month: "short",
        day: "numeric",
        hour: "numeric",
        minute: "2-digit",
    });
    // Same idea for runs: each series' latest run up to the hovered time.
    const runsAt = (t: Date, active?: string) =>
        seriesNames.flatMap((name) => {
            const last = rows.findLast((r) => r.series === name && r.at <= t);
            return last
                ? [
                      {
                          label: name,
                          value: `${last.status} · ${shortFmt.format(last.at)}`,
                          color: statusColors[
                              last.status === "success" ? 0 : 1
                          ],
                          active: name === active,
                      },
                  ]
                : [];
        });

    const sizedSeries = $derived(
        seriesNames.filter((n) => sized.some((r) => r.series === n)),
    );
    // Headline: latest snapshot of every plan, summed.
    const totalSize = $derived(
        [...new Map(sized.map((r) => [r.series, r.size])).values()].reduce(
            (a, b) => a + b,
            0,
        ),
    );

    const sizeChart = $derived(
        defineChart({
            marks: [
                // y1/y2 keeps plans overlaid; a bare y would stack them.
                areaY(sized, {
                    x: "at",
                    y1: 0,
                    y2: "size",
                    color: "series",
                    fillOpacity: 0.08,
                }),
                lineY(sized, {
                    x: "at",
                    y: "size",
                    color: "series",
                    strokeWidth: 1.5,
                }),
                crosshair({
                    x: { strokeDasharray: "3 3", strokeOpacity: 0.6 },
                    y: false,
                }),
            ],
            scales: {
                x: {
                    scale: scaleUtc,
                    axis: {
                        line: false,
                        ticks: { ...ticks, format: dayFmt.format },
                    },
                },
                y: {
                    scale: scaleLinear,
                    nice: true,
                    grid,
                    axis: {
                        line: false,
                        ticks: { ...ticks, count: 4, format: formatBytes },
                    },
                },
            },
            color: { domain: sizedSeries },
            focus: focusSeries<Row, Date, number>(),
            maxFocusDistance: Number.POSITIVE_INFINITY,
            tooltip: {
                use: tooltip,
                className: "ps-tooltip",
                content: (points, { primaryPoint }) => ({
                    title: stampFmt.format(points[0]?.xValue as Date),
                    rows: sizesAt(
                        points[0]?.xValue as Date,
                        primaryPoint?.groupLabel,
                    ),
                }),
            },
        }),
    );

    const failedCount = $derived(
        rows.filter((r) => r.status === "failed").length,
    );

    const runsChart = $derived(
        defineChart({
            marks: [dot(rows, { x: "at", y: "series", color: "status", r: 4 })],
            scales: {
                x: {
                    scale: scaleUtc,
                    grid,
                    axis: {
                        line: false,
                        ticks: { ...ticks, format: dayFmt.format },
                    },
                },
                y: {
                    scale: () => scalePoint<string>().padding(0.5),
                    axis: { line: false, ticks },
                },
            },
            color: { domain: ["success", "failed"], range: statusColors },
            // hover anywhere, like the size chart, not only on a dot
            focus: focusSeries<Row, Date, string>(),
            maxFocusDistance: Number.POSITIVE_INFINITY,
            tooltip: {
                use: tooltip,
                className: "ps-tooltip",
                content: (points, { primaryPoint }) => ({
                    title: stampFmt.format(points[0]?.xValue as Date),
                    rows: runsAt(
                        points[0]?.xValue as Date,
                        String(primaryPoint?.yValue),
                    ),
                }),
            },
        }),
    );
</script>

{#snippet legend(names: string[], colors?: string[])}
    <ul
        class="flex flex-wrap gap-x-4 gap-y-1 font-mono text-xs text-muted-foreground"
    >
        {#each names as name, i (name)}
            <li class="flex items-center gap-1.5">
                <span
                    class="size-2 rounded-[2px]"
                    style:background={colors?.[i] ??
                        `var(--ts-chart-${(i % 6) + 1})`}
                ></span>
                {name}
            </li>
        {/each}
    </ul>
{/snippet}

{#if runs.isError}
    <p role="alert" class="text-destructive">{runs.error.message}</p>
{:else if runs.isPending}
    <p class="text-muted-foreground">Loading runs…</p>
{:else if rows.length + active.length === 0}
    <p class="text-muted-foreground">No runs yet.</p>
{:else}
    <section class="ps-card">
        <header class="flex items-end justify-between gap-4">
            <div>
                <h2 class="ps-label">Snapshot size</h2>
                <p class="ps-value">{formatBytes(totalSize)}</p>
            </div>
            {@render legend(sizedSeries)}
        </header>
        {#if sized.length}
            <Chart
                definition={sizeChart}
                ariaLabel="Snapshot size over time, per plan"
                height={240}
            />
        {:else}
            <p class="text-sm text-muted-foreground">
                No successful runs with size data yet.
            </p>
        {/if}
    </section>

    <section class="ps-card">
        <header class="flex items-end justify-between gap-4">
            <div>
                <h2 class="ps-label">Backup runs</h2>
                <p class="ps-value">
                    {rows.length}
                    {#if failedCount}<span class="text-sm text-destructive">
                            {failedCount} failed
                        </span>{/if}
                </p>
            </div>
            {@render legend(["success", "failed"], statusColors)}
        </header>
        <Chart
            definition={runsChart}
            ariaLabel="When each plan's backups ran, by status"
            height={60 + 40 * seriesNames.length}
        />
    </section>

    {#if table}
        <section class="flex flex-col gap-2">
            <h2 class="font-semibold">Recent runs</h2>
            <div class="overflow-x-auto">
                <table class="w-full text-left text-sm">
                    <thead class="text-muted-foreground">
                        <tr>
                            <th class="p-2">Started</th>
                            <th class="p-2">
                                {filter.plan ? "Instance" : "Plan"}
                            </th>
                            <th class="p-2">Status</th>
                            <th class="p-2">Duration</th>
                            <th class="p-2">Size</th>
                            <th class="p-2">Files</th>
                            <th class="p-2">Snapshot / error</th>
                        </tr>
                    </thead>
                    <tbody>
                        {#each active as r (r.id)}
                            {@const current = r.steps?.findLast(
                                (s) => !s.finishedAt,
                            )}
                            <tr class="border-t">
                                <td class="p-2 whitespace-nowrap">
                                    <a
                                        href={resolve("/(app)/runs/[run]", {
                                            run: r.id,
                                        })}
                                        class="hover:underline"
                                    >
                                        {pbDate(r.startedAt)?.toLocaleString()}
                                    </a>
                                </td>
                                <td class="p-2">
                                    {filter.plan
                                        ? (r.expand?.instance?.name ??
                                          r.instance)
                                        : (r.expand?.plan?.name ?? r.plan)}
                                </td>
                                <td class="p-2 text-chart-1">
                                    <span
                                        class="inline-flex items-center gap-1.5"
                                    >
                                        <span
                                            class="size-2 animate-pulse rounded-full bg-chart-1"
                                            aria-hidden="true"
                                        ></span>{r.status}
                                    </span>
                                </td>
                                <td class="p-2 whitespace-nowrap tabular-nums">
                                    {r.status === "running"
                                        ? duration(
                                              r.startedAt,
                                              new Date(now).toISOString(),
                                          )
                                        : "—"}
                                </td>
                                <td
                                    class="max-w-0 p-2 text-muted-foreground"
                                    colspan="3"
                                >
                                    {#if r.status === "pending"}
                                        waiting for the instance to start it
                                    {:else if current}
                                        <RunProgress step={current} />
                                    {:else}
                                        starting
                                    {/if}
                                </td>
                            </tr>
                        {/each}
                        {#each newest as r, i (r.id)}
                            {@const delta = sizeDelta(r, newest.slice(i + 1))}
                            {@const changed = changedFiles(r)}
                            <tr class="border-t">
                                <td class="p-2 whitespace-nowrap">
                                    <a
                                        href={resolve("/(app)/runs/[run]", {
                                            run: r.id,
                                        })}
                                        class="hover:underline"
                                    >
                                        {r.at.toLocaleString()}
                                    </a>
                                </td>
                                <td class="p-2">
                                    {#if filter.plan && r.instance}
                                        <a
                                            href={resolve(
                                                "/(app)/instances/[instance]",
                                                { instance: r.instance },
                                            )}
                                            class="hover:underline"
                                        >
                                            {r.series}
                                        </a>
                                    {:else if r.expand?.plan}
                                        <a
                                            href={resolve(
                                                "/(app)/plans/[plan]",
                                                { plan: r.plan },
                                            )}
                                            class="hover:underline"
                                        >
                                            {r.series}
                                        </a>
                                    {:else}
                                        {r.series}
                                    {/if}
                                </td>
                                <td
                                    class={[
                                        "p-2",
                                        r.status === "failed"
                                            ? "text-destructive"
                                            : "text-chart-3",
                                    ]}
                                >
                                    {r.status}
                                </td>
                                <td class="p-2 whitespace-nowrap tabular-nums">
                                    {duration(r.startedAt, r.finishedAt)}
                                </td>
                                <td class="p-2 whitespace-nowrap">
                                    {r.size ? formatBytes(r.size) : "—"}
                                    {#if delta !== null}
                                        <span
                                            class="text-xs text-muted-foreground"
                                            title="since the previous run"
                                        >
                                            {formatDelta(delta)}
                                        </span>
                                    {/if}
                                </td>
                                <td class="p-2 whitespace-nowrap">
                                    {r.fileCount
                                        ? r.fileCount.toLocaleString()
                                        : "—"}
                                    {#if changed !== null}
                                        <span
                                            class="text-xs text-muted-foreground"
                                            title="new or modified files"
                                        >
                                            {changed === r.fileCount
                                                ? "all new"
                                                : `${changed.toLocaleString()} changed`}
                                        </span>
                                    {/if}
                                </td>
                                <td
                                    class="max-w-md truncate p-2 font-mono text-xs"
                                    title={r.error || r.snapshotId}
                                >
                                    {r.error || r.snapshotId}
                                </td>
                            </tr>
                        {/each}
                    </tbody>
                </table>
            </div>
        </section>
    {/if}
{/if}

<style>
    .ps-card {
        display: flex;
        flex-direction: row;
        gap: 1rem;
        padding: 1rem 1.25rem;
        border: 1px solid var(--border);
        border-radius: 0.5rem;
        background: var(--card);
        color: var(--muted-foreground);
        font-family: var(--font-mono);
        font-size: 11px;
        /* App chart tokens, PlanetScale orange first. */
        --ts-chart-1: var(--chart-1);
        --ts-chart-2: var(--chart-2);
        --ts-chart-3: var(--chart-4);
        --ts-chart-4: var(--chart-5);
        --ts-chart-5: var(--chart-3);
        --ts-chart-tooltip-background: var(--background);
        --ts-chart-tooltip-color: var(--card-foreground);
        --ts-chart-tooltip-border: 1px solid var(--border);
        --ts-chart-tooltip-border-radius: 0.375rem;
        --ts-chart-tooltip-shadow: 0 8px 24px rgb(0 0 0 / 0.5);
        --ts-chart-tooltip-font: 12px var(--font-mono);
        --ts-chart-tooltip-padding: 0.5rem 0.75rem;
    }
    .ps-label {
        font-family: var(--font-sans);
        font-size: 0.8125rem;
    }
    .ps-value {
        display: flex;
        align-items: baseline;
        gap: 0.5rem;
        font-family: var(--font-sans);
        font-size: 1.5rem;
        font-weight: 600;
        color: var(--card-foreground);
        font-variant-numeric: tabular-nums;
    }
    /* Charts take focus on click (for arrow-key navigation); only keyboard focus gets a ring, a quiet one. */
    .ps-card :global([tabindex]:focus) {
        outline: none;
    }
    .ps-card :global([tabindex]:focus-visible) {
        outline: 1px solid var(--ring);
        outline-offset: 2px;
        border-radius: 0.25rem;
    }
    .ps-card :global(.ps-tooltip) {
        --ts-chart-tooltip-active-row-background: transparent;
        --ts-chart-tooltip-active-row-shadow: none;
    }
</style>
