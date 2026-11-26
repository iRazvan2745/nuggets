import { pbDate } from './format';
import type { Run } from './pb/types';

export const STRIP = 20; // runs per plan in the status strip

/** Pending and running runs; everything else about runs only counts finished ones. */
export const isActive = (r: Run) => r.status === 'pending' || r.status === 'running';

/** Home page numbers from finished runs sorted newest first. */
export function summarize(runs: Run[], now = Date.now()) {
	const plans = new Map<string, { recent: Run[]; lastOk?: Run }>();
	const latest = new Map<string, Run>(); // newest run per plan × instance
	let ok24h = 0;
	let failed24h = 0;
	for (const r of runs) {
		if (isActive(r)) continue;
		let p = plans.get(r.plan);
		if (!p) plans.set(r.plan, (p = { recent: [] }));
		if (p.recent.length < STRIP) p.recent.push(r);
		if (!p.lastOk && r.status === 'success') p.lastOk = r;
		const k = `${r.plan}/${r.instance}`;
		if (!latest.has(k)) latest.set(k, r);
		if (now - (pbDate(r.startedAt)?.getTime() ?? 0) < 86_400_000) {
			if (r.status === 'success') ok24h++;
			else failed24h++;
		}
	}
	// A plan is failing while any instance's latest run of it failed.
	const failing = [...latest.values()].filter((r) => r.status === 'failed');
	return { plans, failing, ok24h, failed24h };
}

/** Files kopia re-read because they were new or modified, over a run's snapshots; null when unknown (older runs). */
export function changedFiles(r: Run) {
	const paths = r.steps?.filter((s) => s.kind === 'path' && s.snapshotId) ?? [];
	if (!paths.length || paths.some((s) => s.changedFiles == null)) return null;
	return paths.reduce((sum, s) => sum + (s.changedFiles ?? 0), 0);
}

/**
 * How much a run's snapshot size changed since the previous successful run of the same plan on the
 * same instance, from runs sorted newest first; null without one. Kopia doesn't record how many bytes
 * of changed files it read, so this net change is the size figure there is.
 */
export function sizeDelta(r: Run, older: Run[]) {
	if (r.status !== 'success' || !r.size) return null;
	const prev = older.find(
		(p) => p.plan === r.plan && p.instance === r.instance && p.status === 'success' && p.size > 0
	);
	return prev ? r.size - prev.size : null;
}
