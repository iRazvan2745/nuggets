<script lang="ts">
	import { createQuery, useQueryClient } from '@tanstack/svelte-query';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import RunHistory from '#lib/components/run-history.svelte';
	import Pause from '@lucide/svelte/icons/pause';
	import Play from '@lucide/svelte/icons/play';
	import { getPlan, getSchedule, snapshotNow } from '#lib/pb/collections.ts';
	import { pbDate } from '#lib/format.ts';
	import { pb } from '#lib/pb/superuser.ts';

	const id = $derived(page.params.plan ?? '');

	// shares the overview's request
	const schedule = createQuery(() => ({
		queryKey: ['schedule'],
		queryFn: () => getSchedule(pb),
		refetchInterval: 60_000
	}));
	const nextFmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

	const plan = createQuery(() => ({
		queryKey: ['plans', id],
		queryFn: () => getPlan(pb, id)
	}));

	const queryClient = useQueryClient();
	let toggling = $state(false);
	let toggleError = $state('');
	async function togglePause(paused: boolean) {
		toggling = true;
		toggleError = '';
		try {
			await pb.collection('plans').update(id, { paused });
			await queryClient.invalidateQueries({ queryKey: ['plans'] });
		} catch (e) {
			toggleError = (e as Error).message;
		} finally {
			toggling = false;
		}
	}

	// The run itself lands in the history below when it finishes (it refetches every 30s).
	let starting = $state(false);
	let started = $state<{ text: string; ok: boolean } | null>(null);
	async function start() {
		starting = true;
		started = null;
		try {
			const r = await snapshotNow(pb, id);
			const others = [
				r.busy.length && `already running on ${r.busy.join(', ')}`,
				r.offline.length && `offline: ${r.offline.join(', ')}`
			]
				.filter(Boolean)
				.join(' · ');
			started = r.started.length
				? {
						text: [`Started on ${r.started.join(', ')}`, others].filter(Boolean).join(' · '),
						ok: true
					}
				: {
						text: `Nothing started; ${others || 'no instances run this plan'}`,
						ok: !!r.busy.length
					};
		} catch (e) {
			started = { text: (e as Error).message, ok: false };
		} finally {
			starting = false;
		}
	}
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
					<span class="font-mono">{p.paths.join(', ')}</span> → {p.expand?.repository?.name ??
						p.repository}
					· <span class="font-mono">{p.schedule}</span>
					{#if p.paused}<span
							class="ml-1 rounded bg-amber-500/15 px-1.5 py-0.5 text-xs font-medium text-amber-500"
							>paused</span
						>{:else if schedule.data?.[p.id]?.next}
						· next run {nextFmt.format(pbDate(schedule.data[p.id].next) ?? 0)}
						{#if p.catchUp}<span class="text-xs">(catches up after restarts)</span>{/if}
					{/if}
				</p>
				<p class="text-sm text-muted-foreground">
					Runs on
					{#each p.expand?.instances ?? [] as i, n (i.id)}
						{n ? ', ' : ''}<a
							href={resolve('/(app)/instances/[instance]', { instance: i.id })}
							class="text-foreground hover:underline">{i.name}</a
						>
					{/each}
				</p>
				{#each schedule.data?.[p.id]?.overdue ?? [] as o (o.instance)}
					<p role="status" class="text-sm text-amber-500">
						{p.expand?.instances?.find((i) => i.id === o.instance)?.name ?? o.instance} missed the last
						2 scheduled runs; it's online, so check its worker log and timezone.
					</p>
				{/each}
			</div>
			<div class="flex flex-col items-end gap-2">
				<div class="flex gap-2">
					<button
						type="button"
						onclick={start}
						disabled={starting}
						class="inline-flex items-center gap-1.5 rounded-md bg-chart-3/15 px-3.5 py-1.5 text-sm font-medium text-chart-3 ring-1 ring-chart-3/40 ring-inset hover:bg-chart-3/25 disabled:opacity-50"
					>
						<Play class="size-3.5 fill-current" aria-hidden="true" />
						{starting ? 'Starting…' : 'Snapshot now'}
					</button>
					<button
						type="button"
						onclick={() => togglePause(!p.paused)}
						disabled={toggling}
						title={p.paused
							? 'Let the schedule fire again'
							: 'Stop the schedule; snapshot now still works'}
						class="inline-flex items-center gap-1.5 rounded-md border px-3.5 py-1.5 text-sm hover:bg-muted disabled:opacity-50"
					>
						{#if p.paused}<Play class="size-3.5" aria-hidden="true" /> Resume{:else}<Pause
								class="size-3.5"
								aria-hidden="true"
							/> Pause{/if}
					</button>
					<a
						href={resolve('/(app)/plans/[plan]/edit', { plan: id })}
						class="rounded-md border px-3.5 py-1.5 text-sm hover:bg-muted">Edit</a
					>
				</div>
				{#if toggleError}<p role="alert" class="text-sm text-destructive">{toggleError}</p>{/if}
				{#if started}
					<p
						role="status"
						class={['text-sm', started.ok ? 'text-muted-foreground' : 'text-destructive']}
					>
						{started.text}
					</p>
				{/if}
			</div>
		</header>

		<RunHistory filter={{ plan: id }} />
	{/if}
</main>
