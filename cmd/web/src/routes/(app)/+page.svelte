<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { resolve } from '$app/paths';
	import MainSidebar from '#lib/components/main-sidebar.svelte';
	import RunHistory from '#lib/components/run-history.svelte';
	import RunProgress from '#lib/components/run-progress.svelte';
	import {
		getSchedule,
		hubVersion,
		listInstances,
		listPlans,
		listRepositories,
		listRuns
	} from '#lib/pb/collections.ts';
	import { pb } from '#lib/pb/superuser.ts';
	import {
		ago,
		duration,
		formatBytes,
		formatDelta,
		isOnline,
		isOutdated,
		pbDate
	} from '#lib/format.ts';
	import { STRIP, changedFiles, isActive, sizeDelta, summarize } from '#lib/overview.ts';
	import type { Run } from '#lib/pb/types.ts';

	// Keys match the sidebars and RunHistory, so they share requests and cache.
	const instances = createQuery(() => ({
		queryKey: ['instances'],
		queryFn: () => listInstances(pb),
		refetchInterval: 30_000
	}));
	const plans = createQuery(() => ({ queryKey: ['plans', {}], queryFn: () => listPlans(pb) }));
	const runs = createQuery(() => ({
		queryKey: ['runs', {}],
		// shortcut: only the newest 1000 runs count (PocketBase's per-page cap); must match RunHistory, same cache key
		queryFn: () => listRuns(pb, { perPage: 1000 }),
		refetchInterval: 30_000
	}));

	// A dead worker's record stops changing, so tick the clock for isOnline and ages.
	let now = $state(Date.now());
	const active = $derived((runs.data?.items ?? []).filter(isActive));
	const finished = $derived((runs.data?.items ?? []).filter((r) => !isActive(r)));
	$effect(() => {
		// every second while something runs, for its elapsed time
		const t = setInterval(() => (now = Date.now()), active.length ? 1000 : 30_000);
		return () => clearInterval(t);
	});

	const s = $derived(summarize(runs.data?.items ?? [], now));
	// Ignore failures from instances since removed from their plan.
	const assigned = $derived(
		new Set((plans.data ?? []).flatMap((p) => p.instances.map((i) => `${p.id}/${i}`)))
	);
	const failing = $derived(s.failing.filter((r) => assigned.has(`${r.plan}/${r.instance}`)));
	const failingPlans = $derived(new Set(failing.map((r) => r.plan)));
	const online = $derived((instances.data ?? []).filter((i) => isOnline(i, now)));
	const offline = $derived(
		(instances.data ?? []).filter((i) => !isOnline(i, now) && i.lastHealthCheckAt)
	);
	const never = $derived((instances.data ?? []).filter((i) => !i.lastHealthCheckAt));
	const healthy = $derived(
		(plans.data ?? []).filter((p) => s.plans.has(p.id) && !failingPlans.has(p.id))
	);
	const hub = createQuery(() => ({ queryKey: ['version'], queryFn: () => hubVersion(pb) }));
	const outdated = $derived((instances.data ?? []).filter((i) => isOutdated(i, hub.data)));
	const schedule = createQuery(() => ({
		queryKey: ['schedule'],
		queryFn: () => getSchedule(pb),
		refetchInterval: 60_000
	}));
	// plans an online instance stopped running: it missed the last two scheduled runs
	const overdue = $derived(
		(plans.data ?? []).flatMap((p) =>
			(schedule.data?.[p.id]?.overdue ?? []).map((o) => ({
				plan: p,
				id: o.instance,
				instance: instances.data?.find((i) => i.id === o.instance)?.name ?? o.instance,
				lastRun: o.lastRun
			}))
		)
	);
	const repositories = createQuery(() => ({
		queryKey: ['repositories'],
		queryFn: () => listRepositories(pb)
	}));
	const unhealthy = $derived((repositories.data ?? []).filter((r) => r.healthError));
	const attention = $derived(
		failing.length +
			offline.length +
			never.length +
			outdated.length +
			overdue.length +
			unhealthy.length
	);
	const error = $derived(instances.error ?? plans.error ?? runs.error);

	const name = (r: Run) =>
		`${r.expand?.plan?.name ?? r.plan} @ ${r.expand?.instance?.name ?? r.instance}`;
	const stampFmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
</script>

{#snippet tile(label: string, value: string, detail: string, bad: boolean)}
	<div
		class={['flex flex-col gap-1 rounded-lg border bg-card p-4', bad && 'border-destructive/60']}
	>
		<span class="text-xs tracking-wide text-muted-foreground uppercase">{label}</span>
		<span class={['text-2xl font-semibold tabular-nums', bad && 'text-destructive']}>{value}</span>
		<span class="text-sm text-muted-foreground">{detail}</span>
	</div>
{/snippet}

{#snippet status(ok: boolean)}
	{#if ok}
		<span role="img" aria-label="Succeeded" class="text-chart-3">✓</span>
	{:else}
		<span role="img" aria-label="Failed" class="text-destructive">✕</span>
	{/if}
{/snippet}

<MainSidebar />
<main class="flex min-w-0 flex-1 flex-col gap-6 p-6">
	<h1 class="text-xl font-semibold">Overview</h1>

	{#if error}
		<p role="alert" class="text-destructive">{error.message}</p>
	{:else if !instances.data || !plans.data || !runs.data}
		<p class="text-muted-foreground">Loading…</p>
	{:else if instances.data.length === 0}
		<p class="text-muted-foreground">
			No instances yet. <a href={resolve('/(app)/instances/new')} class="underline">Add one</a> for each
			machine to back up.
		</p>
	{:else}
		<section class="grid grid-cols-1 gap-3 sm:grid-cols-3" aria-label="Summary">
			{@render tile(
				'Instances',
				`${online.length} / ${instances.data.length} online`,
				online.length === instances.data.length
					? 'all reporting'
					: `${instances.data.length - online.length} offline`,
				online.length < instances.data.length
			)}
			{@render tile(
				'Last 24h',
				`${s.ok24h + s.failed24h} runs`,
				`${s.ok24h} ok · ${s.failed24h} failed`,
				s.failed24h > 0
			)}
			{@render tile(
				'Plans',
				`${healthy.length} / ${plans.data.length} healthy`,
				failingPlans.size ? `${failingPlans.size} failing` : 'no failures',
				failingPlans.size > 0
			)}
		</section>

		{#if active.length}
			<section class="flex flex-col gap-2">
				<h2 class="font-semibold">In progress</h2>
				<ul class="divide-y rounded-lg border text-sm">
					{#each active as r (r.id)}
						{@const plan = r.expand?.plan}
						{@const current = r.steps?.findLast((st) => !st.finishedAt)}
						{@const total =
							(plan?.paths.length ?? 0) +
							(plan?.beforeCommand ? 1 : 0) +
							(plan?.afterCommand ? 1 : 0)}
						<li>
							<a
								href={resolve('/(app)/runs/[run]', { run: r.id })}
								class="flex flex-wrap items-center gap-x-3 gap-y-1 p-3 hover:bg-muted"
							>
								<span
									class={[
										'size-2 shrink-0 rounded-full',
										r.status === 'running' ? 'animate-pulse bg-chart-1' : 'bg-muted-foreground'
									]}
									aria-hidden="true"
								></span>
								<span class="font-medium">{name(r)}</span>
								<span class="text-muted-foreground tabular-nums">
									{r.status === 'pending'
										? `pending · asked ${ago(pbDate(r.startedAt), now)}`
										: `running · ${duration(r.startedAt, new Date(now).toISOString())}`}
								</span>
								{#if current}
									<span class="min-w-0 flex-1 text-muted-foreground">
										<RunProgress step={current} />
									</span>
								{/if}
								{#if r.status === 'running' && total}
									<span class="ml-auto text-xs text-muted-foreground tabular-nums">
										step {Math.min((r.steps?.length ?? 0) || 1, total)} of {total}
									</span>
								{/if}
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/if}

		<!-- storage growth + run timeline; shares the ['runs', {}] request above -->
		<div class="flex flex-col gap-4">
			<RunHistory filter={{}} table={false} />
		</div>

		<div class="grid grid-cols-1 gap-6 xl:grid-cols-2">
			<div class="flex min-w-0 flex-col gap-6">
				<section class="flex flex-col gap-2">
					<h2 class="font-semibold">Needs attention</h2>
					{#if attention === 0}
						<p class="rounded-lg border p-3 text-sm text-muted-foreground">
							<span class="text-chart-3" aria-hidden="true">✓</span> All good.
						</p>
					{:else}
						<ul class="divide-y rounded-lg border text-sm">
							{#each failing as r (r.id)}
								<li>
									<a
										href={resolve('/(app)/runs/[run]', { run: r.id })}
										class="flex items-center gap-3 p-3 hover:bg-muted"
									>
										{@render status(false)}
										<span class="shrink-0 font-medium">{name(r)}</span>
										<span class="shrink-0 text-muted-foreground">
											failed {ago(pbDate(r.startedAt), now)}
										</span>
										<span
											class="min-w-0 truncate font-mono text-xs text-muted-foreground"
											title={r.error}
										>
											{r.error}
										</span>
									</a>
								</li>
							{/each}
							{#each overdue as o (`${o.plan.id}/${o.id}`)}
								<li>
									<a
										href={resolve('/(app)/plans/[plan]', { plan: o.plan.id })}
										class="flex items-center gap-3 p-3 hover:bg-muted"
									>
										<span class="text-amber-500" aria-hidden="true">◷</span>
										<span class="shrink-0 font-medium">{o.plan.name} @ {o.instance}</span>
										<span class="text-muted-foreground">
											missed its last 2 scheduled runs · {o.lastRun
												? `last ran ${ago(pbDate(o.lastRun), now)}`
												: 'never ran'}
										</span>
									</a>
								</li>
							{/each}
							{#each unhealthy as repo (repo.id)}
								<li>
									<a
										href={resolve('/(app)/repositories/[repository]', { repository: repo.id })}
										class="flex items-center gap-3 p-3 hover:bg-muted"
									>
										<span class="text-destructive" aria-hidden="true">!</span>
										<span class="shrink-0 font-medium">{repo.name}</span>
										<span class="shrink-0 text-muted-foreground">health check failed</span>
										<span
											class="min-w-0 truncate font-mono text-xs text-muted-foreground"
											title={repo.healthError}>{repo.healthError}</span
										>
									</a>
								</li>
							{/each}
							{#each offline as i (i.id)}
								<li>
									<a
										href={resolve('/(app)/instances/[instance]', { instance: i.id })}
										class="flex items-center gap-3 p-3 hover:bg-muted"
									>
										<span class="text-muted-foreground" aria-hidden="true">○</span>
										<span class="font-medium">{i.name}</span>
										<span class="text-muted-foreground">
											offline since {pbDate(i.lastHealthCheckAt)?.toLocaleString()}
										</span>
									</a>
								</li>
							{/each}
							{#each never as i (i.id)}
								<li>
									<a
										href={resolve('/(app)/instances/[instance]', { instance: i.id })}
										class="flex items-center gap-3 p-3 hover:bg-muted"
									>
										<span class="text-muted-foreground" aria-hidden="true">○</span>
										<span class="font-medium">{i.name}</span>
										<span class="text-muted-foreground">never connected · set up →</span>
									</a>
								</li>
							{/each}
							{#each outdated as i (i.id)}
								<li>
									<a
										href={resolve('/(app)/instances/[instance]', { instance: i.id })}
										class="flex items-center gap-3 p-3 hover:bg-muted"
									>
										<span class="text-amber-500" aria-hidden="true">↑</span>
										<span class="font-medium">{i.name}</span>
										<span class="text-muted-foreground">
											outdated: runs <span class="font-mono">{i.version || 'an old build'}</span>,
											hub is <span class="font-mono">{hub.data}</span>
										</span>
									</a>
								</li>
							{/each}
						</ul>
					{/if}
				</section>

				<section class="flex flex-col gap-2">
					<h2 class="font-semibold">Plans</h2>
					{#if plans.data.length === 0}
						<p class="text-sm text-muted-foreground">
							No plans yet. <a href={resolve('/(app)/plans/new')} class="underline">Create one</a>.
						</p>
					{:else}
						<ul class="divide-y rounded-lg border text-sm">
							{#each plans.data as p (p.id)}
								{@const summary = s.plans.get(p.id)}
								<li>
									<a
										href={resolve('/(app)/plans/[plan]', { plan: p.id })}
										class="flex flex-wrap items-center gap-x-4 gap-y-2 p-3 hover:bg-muted"
									>
										<span class="min-w-0 flex-1 basis-40">
											<span class="block font-medium">{p.name}</span>
											<span class="block truncate text-muted-foreground">
												{p.expand?.instances?.map((i) => i.name).join(', ') || 'no instances'} →
												{p.expand?.repository?.name ?? p.repository}
											</span>
										</span>
										<!-- oldest left, newest right; empty slots pad short histories -->
										<span
											class="flex gap-0.5"
											role="img"
											aria-label={summary
												? `Last ${summary.recent.length} runs: ${summary.recent.filter((r) => r.status === 'failed').length} failed`
												: 'No runs yet'}
										>
											{#each Array(STRIP - (summary?.recent.length ?? 0)) as _, i (i)}
												<span class="h-4 w-1.5 rounded-[1px] bg-muted"></span>
											{/each}
											{#each summary?.recent.toReversed() ?? [] as r (r.id)}
												<span
													class={[
														'h-4 w-1.5 rounded-[1px]',
														r.status === 'success' ? 'bg-chart-3' : 'bg-destructive'
													]}
													title={`${r.expand?.instance?.name ?? r.instance} · ${r.status} · ${stampFmt.format(pbDate(r.startedAt) ?? 0)}`}
												></span>
											{/each}
										</span>
										<span class="w-24 text-right whitespace-nowrap text-muted-foreground">
											{summary?.lastOk
												? `ok ${ago(pbDate(summary.lastOk.startedAt), now)}`
												: 'never ok'}
										</span>
									</a>
								</li>
							{/each}
						</ul>
					{/if}
				</section>
			</div>

			<section class="flex min-w-0 flex-col gap-2">
				<h2 class="font-semibold">Recent runs</h2>
				{#if finished.length === 0}
					<p class="text-sm text-muted-foreground">No runs yet.</p>
				{:else}
					<div class="overflow-x-auto rounded-lg border">
						<table class="w-full text-left text-sm">
							<tbody class="divide-y">
								{#each finished.slice(0, 15) as r, i (r.id)}
									{@const delta = sizeDelta(r, finished.slice(i + 1))}
									{@const changed = changedFiles(r)}
									<tr>
										<td class="w-8 p-2 pl-3">{@render status(r.status === 'success')}</td>
										<td class="p-2 font-medium whitespace-nowrap">
											<a href={resolve('/(app)/runs/[run]', { run: r.id })} class="hover:underline"
												>{name(r)}</a
											>
										</td>
										<td
											class="p-2 whitespace-nowrap text-muted-foreground"
											title={stampFmt.format(pbDate(r.startedAt) ?? 0)}
										>
											{ago(pbDate(r.startedAt), now)}
										</td>
										<td class="p-2 text-right whitespace-nowrap tabular-nums"
											>{duration(r.startedAt, r.finishedAt)}</td
										>
										<td class="p-2 text-right whitespace-nowrap tabular-nums">
											{r.size ? formatBytes(r.size) : '—'}
											<!-- net change: kopia doesn't record how many bytes of changed files it read -->
											<span
												class="block text-xs text-muted-foreground"
												title="Size change since the previous run"
												>{delta === null ? '' : formatDelta(delta)}</span
											>
										</td>
										{#if r.status === 'failed'}
											<td
												class="max-w-xs truncate p-2 pr-3 font-mono text-xs text-destructive"
												title={r.error}>{r.error}</td
											>
										{:else}
											<td class="p-2 pr-3 whitespace-nowrap text-muted-foreground tabular-nums">
												{r.fileCount ? `${r.fileCount.toLocaleString()} files` : ''}
												<span class="block text-xs" title="New or modified files"
													>{changed === null ? '' : `${changed.toLocaleString()} changed`}</span
												>
											</td>
										{/if}
									</tr>
								{/each}
							</tbody>
						</table>
					</div>
				{/if}
			</section>
		</div>
	{/if}
</main>
