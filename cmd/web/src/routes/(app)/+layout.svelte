<script lang="ts">
	import { QueryClient, QueryClientProvider } from '@tanstack/svelte-query';
	import { OverlayHost } from '@ui-sdk/svelte/overlays';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { isSuperuser, pb } from '#lib/pb/superuser.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const queryClient = new QueryClient();

	// Workers report runs as they start, after each step and when they end; refresh whatever shows runs.
	$effect(() => {
		const unsubscribe = pb
			.collection('runs')
			.subscribe('*', () => void queryClient.invalidateQueries({ queryKey: ['runs'] }));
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
