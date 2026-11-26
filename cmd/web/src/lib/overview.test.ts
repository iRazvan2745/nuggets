import { expect, test } from 'vite-plus/test';
import type { Run } from './pb/types';
import { changedFiles, sizeDelta, summarize } from './overview';

const run = (plan: string, instance: string, status: Run['status'], startedAt: string) =>
	({ id: `${plan}${instance}${startedAt}`, plan, instance, status, startedAt }) as Run;

test('summarize', () => {
	const now = Date.parse('2026-01-03T00:00:00Z');
	// newest first, like listRuns
	const s = summarize(
		[
			run('home', 'a', 'success', '2026-01-02 23:00:00.000Z'),
			run('home', 'b', 'failed', '2026-01-02 22:00:00.000Z'),
			run('photos', 'a', 'success', '2026-01-02 21:00:00.000Z'),
			run('photos', 'a', 'failed', '2026-01-02 20:00:00.000Z'), // superseded by the success
			run('home', 'b', 'success', '2026-01-01 10:00:00.000Z') // older than 24h
		],
		now
	);
	expect(s.failing.map((r) => `${r.plan}/${r.instance}`)).toEqual(['home/b']);
	expect(s.ok24h).toBe(2);
	expect(s.failed24h).toBe(2);
	expect(s.plans.get('home')?.recent).toHaveLength(3);
	expect(s.plans.get('home')?.lastOk?.instance).toBe('a');
	expect(s.plans.get('photos')?.lastOk?.startedAt).toBe('2026-01-02 21:00:00.000Z');
});

test('summarize skips runs still going', () => {
	const now = Date.parse('2026-01-03T00:00:00Z');
	const s = summarize(
		[
			run('home', 'a', 'running', '2026-01-02 23:30:00.000Z'),
			run('home', 'a', 'success', '2026-01-02 23:00:00.000Z')
		],
		now
	);
	expect(s.ok24h + s.failed24h).toBe(1);
	expect(s.plans.get('home')?.recent).toHaveLength(1);
});

test('changedFiles', () => {
	const r = (steps: Run['steps']) => ({ steps }) as Run;
	const path = (changedFiles?: number) =>
		({
			kind: 'path',
			name: '/a',
			startedAt: '',
			finishedAt: '',
			snapshotId: 'x',
			changedFiles
		}) as const;
	expect(changedFiles(r(null))).toBeNull();
	expect(changedFiles(r([path(3), path(4)]))).toBe(7);
	expect(changedFiles(r([path(3), path()]))).toBeNull(); // one unknown makes the total unknown
});

test('sizeDelta', () => {
	const sized = (plan: string, status: Run['status'], size: number) =>
		({ plan, instance: 'a', status, size }) as Run;
	const older = [
		sized('other', 'success', 1),
		sized('home', 'failed', 0),
		sized('home', 'success', 100)
	];
	expect(sizeDelta(sized('home', 'success', 150), older)).toBe(50);
	expect(sizeDelta(sized('home', 'success', 150), [])).toBeNull();
	expect(sizeDelta(sized('home', 'failed', 0), older)).toBeNull();
});
