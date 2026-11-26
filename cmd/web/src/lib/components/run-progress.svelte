<script lang="ts">
	import { Progress, ProgressIndicator, ProgressTrack } from '@ui-sdk/svelte/progress';
	import type { Step } from '#lib/pb/types.ts';

	// the step a running run is on
	let { step }: { step: Step } = $props();

	// kopia's "… estimated 400 MB (85.0%) 2s left"; null (indeterminate) while it's still estimating
	const pct = $derived.by(() => {
		const m = step.progress?.match(/\(([\d.]+)%\)/);
		return m ? Number(m[1]) : null;
	});
</script>

<span class="flex min-w-0 items-center gap-3">
	<span class="min-w-0 shrink truncate" title={step.name}>
		{step.kind === 'path' ? 'snapshotting' : step.kind}
		<span class="font-mono text-xs">{step.name}</span>
	</span>
	{#if step.kind === 'path'}
		<Progress value={pct} aria-label="Snapshot progress" class="shrink-0">
			<ProgressTrack class="h-1.5 w-24 overflow-hidden rounded-full bg-muted">
				<ProgressIndicator
					class="h-full bg-chart-1 transition-[width] data-[indeterminate]:w-full data-[indeterminate]:animate-pulse data-[indeterminate]:opacity-40"
				/>
			</ProgressTrack>
		</Progress>
	{/if}
	{#if step.progress}
		<span class="min-w-0 truncate font-mono text-xs" title={step.progress}>{step.progress}</span>
	{/if}
</span>
