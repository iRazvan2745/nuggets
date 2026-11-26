<script lang="ts">
	import { QueryClient, QueryClientProvider } from '@tanstack/svelte-query';
	import { OverlayHost } from '@ui-sdk/svelte/overlays';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { isSuperuser, pb } from '#lib/pb/superuser.ts';
	import type { Run } from '#lib/pb/types.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const queryClient = new QueryClient();

	// Workers report runs as they start, after each step, every couple of seconds of a snapshot's
	// progress, and when they end. Updates to a running run patch it wherever it's cached, rather than
	// refetching every list of runs on each progress tick; anything else refreshes whatever shows runs.
	$effect(() => {
		const unsubscribe = pb.collection('runs').subscribe('*', (e) => {
			if (e.action !== 'update' || e.record.status !== 'running') {
				void queryClient.invalidateQueries({ queryKey: ['runs'] });
				return;
			}
			// realtime records come without expand; keep the cached one's
			const patch = (r: Run) => (r.id === e.record.id ? { ...e.record, expand: r.expand } : r);
			queryClient.setQueriesData<Run | { items: Run[] } | null>({ queryKey: ['runs'] }, (old) =>
				!old ? old : 'items' in old ? { ...old, items: old.items.map(patch) } : patch(old)
			);
		});
		return () => void unsubscribe.then((stop) => stop()).catch(() => {});
	});

	// Sign-out and expired sessions (cleared on 401) both land here.
	$effect(() =>
		pb.authStore.onChange(() => {
			if (!isSuperuser(pb)) void goto(resolve('/login'));
		})
	);
</script>

<QueryClientProvider client={queryClient}>
	<div class="flex flex-row">
		{@render children()}
	</div>
</QueryClientProvider>
<!-- renders confirm() questions (delete buttons) as alert dialogs -->
<OverlayHost />
