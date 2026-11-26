<script lang="ts">
    import { createQuery } from "@tanstack/svelte-query";
    import { areaY, defineChart, dot, lineY, type ChartPoint } from "@tanstack/charts";
    import { crosshair } from "@tanstack/charts/crosshair";
    import { Chart } from "@tanstack/charts/svelte";
    import { scaleLinear } from "@tanstack/charts/scales/linear";
    import { scalePoint } from "@tanstack/charts/scales/point";
    import { scaleUtc } from "@tanstack/charts/scales/time";
    import { tooltip } from "@tanstack/charts/tooltip";
    import { resolve } from "$app/paths";
    import { listRuns } from "#lib/pb/collections.ts";
    import { pb } from "#lib/pb/superuser.ts";
    import { formatBytes, pbDate } from "#lib/format.ts";

    let { filter }: { filter: { instance?: string; plan?: string } } = $props();

    const runs = createQuery(() => ({
        queryKey: ["runs", filter],
        // shortcut: only the newest 200 runs feed the charts and table; paginate when history matters
        queryFn: () => listRuns(pb, { ...filter, perPage: 200 }),
    }));

    // Oldest first so lines draw left to right.
    const rows = $derived(
        (runs.data?.items ?? [])
            .map((r) => ({
                ...r,
                at: pbDate(r.startedAt) ?? new Date(0),
                // One series per plan; on a plan page, one per instance running it.
                series: filter.plan ? (r.expand?.instance?.name ?? r.instance) : (r.expand?.plan?.name ?? r.plan),
                seconds:
                    ((pbDate(r.finishedAt)?.getTime() ?? 0) -
                        (pbDate(r.startedAt)?.getTime() ?? 0)) /
                    1000,
            }))
            .reverse(),
    );
    // Failed and pre-stats runs report size 0; leave them out of the usage line.
    const sized = $derived(rows.filter((r) => r.status === "success" && r.size > 0));
    const seriesNames = $derived([...new Set(rows.map((r) => r.series))]);

    // PlanetScale-style chrome: dashed hairline grid, no axis lines or tick stubs.
    const grid = { strokeDasharray: "2 4", strokeOpacity: 0.25 };
    const ticks = { size: 0, padding: 8 };
    const dayFmt = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" });
    const stampFmt = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
    // Area and line both emit a point per plan; keep one row per series.
    const tooltipRows = (points: readonly ChartPoint[], value: (p: ChartPoint) => string, primary?: ChartPoint) =>
        [...new Map(points.map((p) => [p.groupLabel, p])).values()].map((p) => ({
            label: p.groupLabel,
            value: value(p),
            color: p.color,
            active: p.groupLabel === primary?.groupLabel,
        }));
    const statusColors = ["#27b648", "#d92038"]; // --chart-3, --destructive

    const sizedSeries = $derived(seriesNames.filter((n) => sized.some((r) => r.series === n)));
    // Headline: latest snapshot of every plan, summed.
    const totalSize = $derived(
        [...new Map(sized.map((r) => [r.series, r.size])).values()].reduce((a, b) => a + b, 0),
    );

    const sizeChart = $derived(
        defineChart({
            marks: [
                // y1/y2 keeps plans overlaid; a bare y would stack them.
                areaY(sized, { x: "at", y1: 0, y2: "size", color: "series", fillOpacity: 0.08 }),
                lineY(sized, { x: "at", y: "size", color: "series", strokeWidth: 1.5 }),
                crosshair({ x: { strokeDasharray: "3 3", strokeOpacity: 0.6 }, y: false }),
            ],
            scales: {
                x: { scale: scaleUtc, axis: { line: false, ticks: { ...ticks, format: dayFmt.format } } },
                y: {
                    scale: scaleLinear,
                    nice: true,
                    grid,
                    axis: { line: false, ticks: { ...ticks, count: 4, format: formatBytes } },
                },
            },
            color: { domain: sizedSeries },
            focus: "group-x",
            maxFocusDistance: Number.POSITIVE_INFINITY,
            tooltip: {
                use: tooltip,
                className: "ps-tooltip",
                content: (points, { primaryPoint }) => ({
                    title: stampFmt.format(points[0]?.xValue as Date),
                    rows: tooltipRows(points, (p) => formatBytes(p.yValue as number), primaryPoint),
                }),
            },
        }),
    );

    const failedCount = $derived(rows.filter((r) => r.status === "failed").length);

    const runsChart = $derived(
        defineChart({
            marks: [dot(rows, { x: "at", y: "series", color: "status", r: 4 })],
            scales: {
                x: {
                    scale: scaleUtc,
                    grid,
                    axis: { line: false, ticks: { ...ticks, format: dayFmt.format } },
                },
                y: { scale: () => scalePoint<string>().padding(0.5), axis: { line: false, ticks } },
            },
            color: { domain: ["success", "failed"], range: statusColors },
            tooltip: {
                use: tooltip,
                className: "ps-tooltip",
                content: (points) => ({
                    title: stampFmt.format(points[0]?.xValue as Date),
                    rows: points.map((p) => ({ label: String(p.yValue), value: p.groupLabel, color: p.color })),
                }),
            },
        }),
    );
</script>

{#snippet legend(names: string[], colors?: string[])}
    <ul class="flex flex-wrap gap-x-4 gap-y-1 font-mono text-xs text-muted-foreground">
        {#each names as name, i (name)}
            <li class="flex items-center gap-1.5">
                <span class="size-2 rounded-[2px]" style:background={colors?.[i] ?? `var(--ts-chart-${(i % 6) + 1})`}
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
{:else if rows.length === 0}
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
            <Chart definition={sizeChart} ariaLabel="Snapshot size over time, per plan" height={240} />
        {:else}
            <p class="text-sm text-muted-foreground">No successful runs with size data yet.</p>
        {/if}
    </section>

    <section class="ps-card">
        <header class="flex items-end justify-between gap-4">
            <div>
                <h2 class="ps-label">Backup runs</h2>
                <p class="ps-value">
                    {rows.length}
                    {#if failedCount}<span class="text-sm text-destructive">{failedCount} failed</span>{/if}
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

    <section class="flex flex-col gap-2">
        <h2 class="font-semibold">Recent runs</h2>
        <div class="overflow-x-auto">
            <table class="w-full text-left text-sm">
                <thead class="text-muted-foreground">
                    <tr>
                        <th class="p-2">Started</th>
                        <th class="p-2">{filter.plan ? "Instance" : "Plan"}</th>
                        <th class="p-2">Status</th>
                        <th class="p-2">Duration</th>
                        <th class="p-2">Size</th>
                        <th class="p-2">Files</th>
                        <th class="p-2">Snapshot / error</th>
                    </tr>
                </thead>
                <tbody>
                    {#each rows.toReversed() as r (r.id)}
                        <tr class="border-t">
                            <td class="p-2 whitespace-nowrap">{r.at.toLocaleString()}</td>
                            <td class="p-2">
                                {#if filter.plan && r.instance}
                                    <a
                                        href={resolve("/(app)/instances/[instance]", { instance: r.instance })}
                                        class="hover:underline">{r.series}</a
                                    >
                                {:else if r.expand?.plan}
                                    <a href={resolve("/(app)/plans/[plan]", { plan: r.plan })} class="hover:underline"
                                        >{r.series}</a
                                    >
                                {:else}
                                    {r.series}
                                {/if}
                            </td>
                            <td class={["p-2", r.status === "failed" && "text-destructive"]}>
                                {r.status}
                            </td>
                            <td class="p-2">{r.seconds.toFixed(1)}s</td>
                            <td class="p-2">{r.size ? formatBytes(r.size) : "—"}</td>
                            <td class="p-2">{r.fileCount || "—"}</td>
                            <td class="max-w-md truncate p-2 font-mono text-xs" title={r.error || r.snapshotId}>
                                {r.error || r.snapshotId}
                            </td>
                        </tr>
                    {/each}
                </tbody>
            </table>
        </div>
    </section>
{/if}

<style>
    .ps-card {
        display: flex;
        flex-direction: column;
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
    .ps-card :global(.ps-tooltip) {
        --ts-chart-tooltip-active-row-background: transparent;
        --ts-chart-tooltip-active-row-shadow: none;
    }
</style>
