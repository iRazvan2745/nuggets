<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import ArrowLeft from '@lucide/svelte/icons/arrow-left';
	import FileBrowser from '#lib/components/file-browser.svelte';
	import MainSidebar from '#lib/components/main-sidebar.svelte';
	import { confirm } from '@ui-sdk/svelte/alert-dialog';
	import { getRun, previousRun, stopRun } from '#lib/pb/collections.ts';
	import { pb } from '#lib/pb/superuser.ts';
	import { duration, formatBytes, formatDelta, pbDate } from '#lib/format.ts';
	import { changedFiles, isActive, sizeDelta } from '#lib/overview.ts';

	const id = $derived(page.params.run ?? '');
	// under ['runs'], so the layout's realtime refresh keeps a running run live
	const run = createQuery(() => ({ queryKey: ['runs', 'one', id], queryFn: () => getRun(pb, id) }));
	const prev = createQuery(() => ({
		queryKey: ['runs', 'previous', id],
		queryFn: () => previousRun(pb, run.data!),
		enabled: run.data?.status === 'success'
	}));

	const active = $derived(run.data ? isActive(run.data) : false);

	// stays "Stopping…" until the run's end arrives over realtime; kopia may take a moment to stop
	let stopRequested = $state('');
	const stopping = $derived(active && stopRequested === id);
	let stopError = $state('');
	async function stop() {
		const ok = await confirm({
			title: 'Stop this run?',
			description:
				"Kopia stops where it is and this run fails without a snapshot of the path it's on; finished paths keep theirs. The plan's after command still runs.",
			confirmLabel: 'Stop'
		});
		if (!ok) return;
		stopError = '';
		stopRequested = id;
		try {
			await stopRun(pb, id);
		} catch (e) {
			stopError = (e as Error).message;
			stopRequested = '';
		}
	}
	let now = $state(Date.now());
	$effect(() => {
		if (!active) return;
		const t = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(t);
	});
	const nowStamp = $derived(new Date(now).toISOString());
	// what hasn't finished yet ends now
	const end = (s: string) => s || nowStamp;

	const ms = (s: string) => pbDate(s)?.getTime() ?? 0;
	// Each step as a bar across the run's span; tiny steps still get a visible sliver.
	const timeline = $derived.by(() => {
		const r = run.data;
		if (!r?.steps?.length) return [];
		const t0 = ms(r.startedAt);
		const span = Math.max(1, ms(end(r.finishedAt)) - t0);
		return r.steps.map((s) => ({
			...s,
			left: ((ms(s.startedAt) - t0) / span) * 100,
			width: Math.max(((ms(end(s.finishedAt)) - ms(s.startedAt)) / span) * 100, 0.5)
		}));
	});
	// What the file browser can open: one snapshot per backed-up path. Older runs only have the ids.
	const roots = $derived.by(() => {
		const r = run.data;
		if (!r) return [];
		if (r.steps?.length) {
			return r.steps.flatMap((s) =>
				s.snapshotId ? [{ label: s.name, snapshot: s.snapshotId }] : []
			);
		}
		return r.snapshotId
			.split(' ')
			.filter(Boolean)
			.map((snapshot, i) => ({ label: `snapshot ${i + 1}`, snapshot }));
	});
	const stampFmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'medium' });
	const kindLabel = { before: 'before', path: 'snapshot', after: 'after' };
	const pills = {
		success: ['Succeeded', 'bg-chart-3/15 text-chart-3 ring-chart-3/40'],
		failed: ['Failed', 'bg-destructive/15 text-destructive ring-destructive/40'],
		running: ['Running', 'bg-chart-1/15 text-chart-1 ring-chart-1/40'],
		pending: ['Pending', 'bg-muted text-muted-foreground ring-border']
	};
</script>

{#snippet tile(label: string, value: string, detail = '', detailTitle = '')}
	<div class="flex flex-col gap-1 rounded-lg border bg-card p-4">
		<span class="text-xs tracking-wide text-muted-foreground uppercase">{label}</span>
		<span class="truncate text-xl font-semibold tabular-nums">{value}</span>
		{#if detail}
			<span class="text-sm text-muted-foreground tabular-nums" title={detailTitle}>{detail}</span>
		{/if}
	</div>
{/snippet}

<MainSidebar />
<main class="flex min-w-0 flex-1 flex-col gap-6 p-6">
	{#if run.isPending}
		<p class="text-muted-foreground">Loading…</p>
	{:else if run.isError}
		<p role="alert" class="text-destructive">{run.error.message}</p>
	{:else}
		{@const r = run.data}
		{@const plan = r.expand?.plan}
		{@const [pillText, pillClass] = pills[r.status]}
		{@const delta = sizeDelta(r, prev.data ? [prev.data] : [])}
		{@const changed = changedFiles(r)}
		<header class="flex flex-col gap-1">
			<a
				href={resolve('/(app)/plans/[plan]', { plan: r.plan })}
				class="flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
			>
				<ArrowLeft class="size-3.5" aria-hidden="true" />
				{plan?.name ?? 'Plan'}
			</a>
			<div class="flex flex-wrap items-center gap-3">
				<h1 class="text-xl font-semibold">
					{plan?.name ?? r.plan} <span class="text-muted-foreground">@</span>
					<a
						href={resolve('/(app)/instances/[instance]', { instance: r.instance })}
						class="hover:underline">{r.expand?.instance?.name ?? r.instance}</a
					>
				</h1>
				<span
					class={['rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset', pillClass]}
					role="status">{pillText}</span
				>
				{#if active}
					<button type="button" onclick={stop} disabled={stopping} class="btn btn-danger ml-auto">
						{stopping ? 'Stopping…' : 'Stop'}
					</button>
				{/if}
				{#if stopError}<p role="alert" class="basis-full text-xs text-destructive">
						{stopError}
					</p>{/if}
			</div>
			<p class="text-sm text-muted-foreground">
				{r.status === 'pending' ? 'Asked for' : 'Started'}
				{stampFmt.format(pbDate(r.startedAt) ?? 0)} → {plan?.expand?.repository?.name ??
					'repository'}
			</p>
		</header>

		{#if r.status === 'pending'}
			<p class="text-sm text-muted-foreground">
				Waiting for {r.expand?.instance?.name ?? 'the instance'} to start it. It starts as soon as the
				instance is connected; this page updates on its own.
			</p>
		{:else}
			<section class="grid grid-cols-2 gap-3 lg:grid-cols-4" aria-label="Summary">
				{@render tile('Duration', duration(r.startedAt, end(r.finishedAt)), active ? 'so far' : '')}
				{@render tile(
					'Size',
					r.size ? formatBytes(r.size) : '—',
					delta === null ? '' : `${formatDelta(delta)} since last run`,
					"Net change in the snapshot's size; kopia doesn't record how many bytes of changed files it read"
				)}
				{@render tile(
					'Files',
					r.fileCount ? r.fileCount.toLocaleString() : '—',
					changed === null ? '' : `${changed.toLocaleString()} new or modified`
				)}
				{@render tile('Snapshots', String(roots.length))}
			</section>
		{/if}

		{#if r.error}
			<pre
				role="alert"
				class="overflow-x-auto rounded-lg border border-destructive/40 bg-destructive/10 p-3 font-mono text-xs whitespace-pre-wrap text-destructive">{r.error}</pre>
		{/if}

		{#if r.status !== 'pending'}
			<section class="flex flex-col gap-2">
				<h2 class="font-semibold">Timeline</h2>
				{#if timeline.length === 0}
					<p class="text-sm text-muted-foreground">
						{active
							? 'Starting…'
							: 'No step timings: this run is from before they were recorded, or it stopped before its first step.'}
					</p>
				{:else}
					<ol class="divide-y rounded-lg border text-sm">
						{#each timeline as s, i (i)}
							<li class="flex flex-col gap-1 p-3">
								<div class="flex items-center gap-3">
									<span class="w-16 shrink-0 text-xs text-muted-foreground"
										>{kindLabel[s.kind]}</span
									>
									<span class="w-48 shrink-0 truncate font-mono text-xs" title={s.name}
										>{s.name}</span
									>
									<!-- position on the run's span; hidden from screen readers, the numbers beside it say the same -->
									<span class="relative h-3 min-w-0 flex-1 rounded-sm bg-muted" aria-hidden="true">
										<span
											class={[
												'absolute inset-y-0 rounded-sm',
												!s.finishedAt
													? 'animate-pulse bg-chart-1'
													: s.error
														? 'bg-destructive'
														: 'bg-chart-3'
											]}
											style:left="{s.left}%"
											style:width="{s.width}%"
										></span>
									</span>
									<span class="w-16 shrink-0 text-right tabular-nums"
										>{duration(s.startedAt, end(s.finishedAt))}</span
									>
									<span
										class="hidden w-36 shrink-0 text-right text-muted-foreground tabular-nums sm:block"
									>
										{s.size ? formatBytes(s.size) : ''}{s.changedFiles != null
											? ` · ${s.changedFiles.toLocaleString()} changed`
											: ''}
									</span>
									{#if !s.finishedAt}
										<span role="img" aria-label="Running" class="w-4 text-chart-1">…</span>
									{:else if s.error}
										<span role="img" aria-label="Failed" class="w-4 text-destructive">✕</span>
									{:else}
										<span role="img" aria-label="Succeeded" class="w-4 text-chart-3">✓</span>
									{/if}
								</div>
								{#if !s.finishedAt && s.progress}
									<p
										class="truncate pl-[4.75rem] font-mono text-xs text-muted-foreground"
										title={s.progress}
									>
										{s.progress}
									</p>
								{/if}
								{#if s.error}
									<p
										class="truncate pl-[4.75rem] font-mono text-xs text-destructive"
										title={s.error}
									>
										{s.error}
									</p>
								{/if}
							</li>
						{/each}
					</ol>
				{/if}
			</section>
		{/if}

		{#if roots.length}
			<FileBrowser run={r.id} {roots} />
		{/if}
	{/if}
</main>
