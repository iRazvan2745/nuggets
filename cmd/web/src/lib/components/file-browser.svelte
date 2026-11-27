<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import ArchiveRestore from '@lucide/svelte/icons/archive-restore';
	import Download from '@lucide/svelte/icons/download';
	import FileIcon from '@lucide/svelte/icons/file';
	import Folder from '@lucide/svelte/icons/folder';
	import { confirm } from '@ui-sdk/svelte/alert-dialog';
	import { downloadUrl, listFiles, restoreOnInstance } from '#lib/pb/collections.ts';
	import { pb } from '#lib/pb/superuser.ts';
	import { formatBytes } from '#lib/format.ts';

	// Browses a run's snapshots live, through the instance that made the run.
	let { run, roots }: { run: string; roots: { label: string; snapshot: string }[] } = $props();

	let rootIndex = $state(0);
	let path = $state(''); // inside the snapshot, no leading slash
	const snapshot = $derived(roots[rootIndex]?.snapshot ?? '');
	const segments = $derived(path ? path.split('/') : []);

	const files = createQuery(() => ({
		queryKey: ['files', run, snapshot, path],
		queryFn: () => listFiles(pb, run, snapshot, path),
		staleTime: Infinity, // snapshots never change
		retry: false // an offline instance won't come back within retries
	}));
	const entries = $derived(
		(files.data?.entries ?? []).toSorted(
			(a, b) => Number(b.type === 'd') - Number(a.type === 'd') || a.name.localeCompare(b.name)
		)
	);

	const join = (name: string) => (path ? `${path}/${name}` : name);
	let downloadError = $state('');
	async function download(p: string, type: 'file' | 'dir') {
		downloadError = '';
		try {
			// a download link, not navigation: if the instance fails, the browser marks the download as
			// failed instead of replacing the app with the error
			const a = Object.assign(document.createElement('a'), {
				href: await downloadUrl(pb, run, snapshot, p, type),
				download: ''
			});
			a.click();
		} catch (e) {
			downloadError = (e as Error).message;
		}
	}
	// restores to the instance's disk, for what's too big to download; one message per restore
	let restores = $state<{ id: number; text: string; ok?: boolean }[]>([]);
	let restoreSeq = 0;
	async function restore(p: string) {
		const label = p || roots[rootIndex]?.label || 'the snapshot';
		const yes = await confirm({
			title: `Restore ${label} on the instance?`,
			description:
				'The instance that made this run writes it to a new folder in its RESTORE_DIR; nothing there is overwritten. Big restores take a while: if you leave this page, the restore still finishes.',
			confirmLabel: 'Restore'
		});
		if (!yes) return;
		const entry = { id: restoreSeq++, text: `Restoring ${label}…` };
		restores.push(entry);
		const set = (text: string, ok: boolean) =>
			(restores = restores.map((r) => (r.id === entry.id ? { ...r, text, ok } : r)));
		try {
			const { target } = await restoreOnInstance(pb, run, snapshot, p);
			set(`Restored ${label} to ${target}`, true);
		} catch (e) {
			set(`Restoring ${label} failed: ${(e as Error).message}`, false);
		}
	}
	// kopia's times have nanoseconds; not every engine parses more than milliseconds
	const mtime = (s: string) => new Date(s.replace(/(\.\d{3})\d+/, '$1'));
	const dateFmt = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
</script>

<section class="flex flex-col gap-2">
	<div class="flex flex-wrap items-center justify-between gap-2">
		<h2 class="font-semibold">Files</h2>
		{#if roots.length > 1}
			<div class="flex flex-wrap gap-1" role="group" aria-label="Snapshot">
				{#each roots as r, i (r.snapshot)}
					<button
						type="button"
						aria-pressed={i === rootIndex}
						onclick={() => ((rootIndex = i), (path = ''))}
						class="rounded-md border px-2.5 py-1 font-mono text-xs hover:bg-muted aria-pressed:bg-muted"
						>{r.label}</button
					>
				{/each}
			</div>
		{/if}
	</div>

	<div class="overflow-hidden rounded-lg border text-sm">
		<div class="flex items-center justify-between gap-2 border-b bg-card px-3 py-2">
			<nav
				aria-label="Folder"
				class="flex min-w-0 flex-1 flex-wrap items-center gap-1 font-mono text-xs"
			>
				<button type="button" class="hover:underline" onclick={() => (path = '')}>
					{roots[rootIndex]?.label}
				</button>
				{#each segments as seg, i (i)}
					<span class="text-muted-foreground" aria-hidden="true">/</span>
					<button
						type="button"
						class="hover:underline"
						aria-current={i === segments.length - 1 ? 'location' : undefined}
						onclick={() => (path = segments.slice(0, i + 1).join('/'))}>{seg}</button
					>
				{/each}
			</nav>
			<button
				type="button"
				onclick={() => download(path, 'dir')}
				class="inline-flex shrink-0 items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs hover:bg-muted"
				title="The instance zips the folder first, so big folders take a while to start"
			>
				<Download class="size-3.5" aria-hidden="true" /> Download folder
			</button>
			<button
				type="button"
				onclick={() => restore(path)}
				class="inline-flex shrink-0 items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs hover:bg-muted"
				title="Write this folder to the instance's RESTORE_DIR"
			>
				<ArchiveRestore class="size-3.5" aria-hidden="true" /> Restore on instance
			</button>
		</div>

		{#each restores as r (r.id)}
			<p
				role="status"
				class={[
					'border-b px-3 py-2 break-words',
					r.ok === false ? 'text-destructive' : r.ok ? '' : 'text-muted-foreground'
				]}
			>
				{r.text}
			</p>
		{/each}
		{#if downloadError}
			<p role="alert" class="border-b px-3 py-2 text-destructive">{downloadError}</p>
		{/if}
		{#if files.isPending}
			<p class="px-3 py-3 text-muted-foreground">Reading the snapshot…</p>
		{:else if files.isError}
			<p role="alert" class="px-3 py-3 text-destructive">{files.error.message}</p>
		{:else if entries.length === 0}
			<p class="px-3 py-3 text-muted-foreground">Empty folder.</p>
		{:else}
			<table class="w-full text-left">
				<tbody class="divide-y">
					{#each entries as f (f.name)}
						<tr class="hover:bg-muted/50">
							<td class="w-full max-w-0 p-2 pl-3">
								{#if f.type === 'd'}
									<button
										type="button"
										class="flex max-w-full items-center gap-2 hover:underline"
										onclick={() => (path = join(f.name))}
									>
										<Folder class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
										<span class="truncate">{f.name}</span>
									</button>
								{:else}
									<span class="flex items-center gap-2">
										<FileIcon class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
										<span class="truncate">{f.name}</span>
									</span>
								{/if}
							</td>
							<td class="p-2 text-right whitespace-nowrap text-muted-foreground tabular-nums">
								{formatBytes(f.type === 'd' ? (f.summ?.size ?? 0) : (f.size ?? 0))}
							</td>
							<td class="hidden p-2 whitespace-nowrap text-muted-foreground sm:table-cell">
								{dateFmt.format(mtime(f.mtime))}
							</td>
							<td class="p-2 pr-3 whitespace-nowrap">
								{#if f.type === 'd' || f.type === 'f'}
									<button
										type="button"
										onclick={() => restore(join(f.name))}
										class="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
										aria-label={`Restore ${f.name} on the instance`}
										title="Restore on the instance"
									>
										<ArchiveRestore class="size-4" aria-hidden="true" />
									</button>
									<button
										type="button"
										onclick={() => download(join(f.name), f.type === 'd' ? 'dir' : 'file')}
										class="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
										aria-label={`Download ${f.name}${f.type === 'd' ? ' as zip' : ''}`}
										title={f.type === 'd' ? 'Download as zip' : 'Download'}
									>
										<Download class="size-4" aria-hidden="true" />
									</button>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</div>
</section>
