<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import { page } from '$app/state';
	import { resolve } from '$app/paths';
	import RunHistory from '#lib/components/run-history.svelte';
	import { getInstance, hubVersion, listPlans } from '#lib/pb/collections.ts';
	import { pb } from '#lib/pb/superuser.ts';
	import { isOnline, isOutdated, pbDate } from '#lib/format.ts';

	const id = $derived(page.params.instance ?? '');

	const instance = createQuery(() => ({
		queryKey: ['instances', id],
		queryFn: () => getInstance(pb, id),
		refetchInterval: 30_000 // keep "last seen" current
	}));
	// A dead worker's record stops changing, so tick the clock for isOnline.
	let now = $state(Date.now());
	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 30_000);
		return () => clearInterval(t);
	});
	const hub = createQuery(() => ({ queryKey: ['version'], queryFn: () => hubVersion(pb) }));
	const plans = createQuery(() => ({
		queryKey: ['plans', { instance: id }],
		queryFn: () => listPlans(pb, id)
	}));
</script>

<main class="flex min-w-0 flex-1 flex-col gap-8 p-6">
	{#if instance.isPending}
		<p class="text-muted-foreground">Loading…</p>
	{:else if instance.isError}
		<p role="alert" class="text-destructive">{instance.error.message}</p>
	{:else}
		<header class="flex items-start justify-between gap-4">
			<div>
				<h1 class="text-xl font-semibold">{instance.data.name}</h1>
				<p class="text-sm text-muted-foreground">
					{isOnline(instance.data, now) ? 'Online' : 'Offline'} · last seen
					{pbDate(instance.data.lastHealthCheckAt)?.toLocaleString() ?? 'never'}
					{#if instance.data.version}· <span class="font-mono">{instance.data.version}</span>{/if}
				</p>
				{#if isOutdated(instance.data, hub.data)}
					<p class="text-sm text-amber-500">
						Outdated: the hub runs <span class="font-mono">{hub.data}</span>. Pull the new
						<span class="font-mono">nuggets-worker</span> image on this machine and restart it.
					</p>
				{/if}
			</div>
			<a
				href={resolve('/(app)/instances/[instance]/edit', { instance: id })}
				class="rounded-md border px-3.5 py-1.5 text-sm hover:bg-muted">Edit</a
			>
		</header>

		<RunHistory filter={{ instance: id }} />

		<section class="flex flex-col gap-2">
			<div class="flex items-center justify-between gap-4">
				<h2 class="font-semibold">Plans</h2>
				<a
					href={`${resolve('/(app)/plans/new')}?instance=${id}`}
					class="rounded-md border px-3 py-1 text-sm hover:bg-muted">New plan</a
				>
			</div>
			{#if plans.isError}
				<p role="alert" class="text-destructive">{plans.error.message}</p>
			{:else if plans.isPending}
				<p class="text-muted-foreground">Loading plans…</p>
			{:else if plans.data.length === 0}
				<p class="text-sm text-muted-foreground">No plans for this instance.</p>
			{:else}
				<ul class="flex flex-col gap-2">
					{#each plans.data as p (p.id)}
						<li>
							<a
								href={resolve('/(app)/plans/[plan]', { plan: p.id })}
								class="block rounded border p-3 text-sm hover:bg-muted"
							>
								<div class="font-medium">{p.name}</div>
								<div class="text-muted-foreground">
									<span class="font-mono">{p.paths.join(', ')}</span> → {p.expand?.repository
										?.name ?? p.repository}
									· <span class="font-mono">{p.schedule}</span>
									{#if p.paused}<span class="text-amber-500">· paused</span>{/if}
								</div>
							</a>
						</li>
					{/each}
				</ul>
			{/if}
		</section>
	{/if}
</main>
