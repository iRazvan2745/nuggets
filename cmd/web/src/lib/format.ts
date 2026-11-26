import type { Instance } from './pb/types';

/** PocketBase dates look like '2006-01-02 15:04:05.000Z'; '' becomes null. */
export const pbDate = (s: string) => (s ? new Date(s.replace(' ', 'T')) : null);

/** Workers poll every 30s, so a check within 2 minutes means the worker is up. */
export const isOnline = (i: Instance, now = Date.now()) =>
	now - (pbDate(i.lastHealthCheckAt)?.getTime() ?? 0) < 2 * 60_000;

// 2026.11-3 as a sortable number; null for anything else, like 'dev' builds
const versionKey = (v: string) => {
	const m = /^(\d{4})\.(\d{2})-(\d+)$/.exec(v);
	return m ? Number(m[1]) * 1e8 + Number(m[2]) * 1e6 + Number(m[3]) : null;
};

/** Whether an instance's worker is an older build than the hub; dev builds never are. */
export function isOutdated(i: Instance, hub: string | undefined) {
	const h = versionKey(hub ?? '');
	if (h === null || !i.lastHealthCheckAt) return false;
	if (!i.version) return true; // from before workers reported their version
	const w = versionKey(i.version);
	return w !== null && w < h;
}

const rtf = new Intl.RelativeTimeFormat(undefined, { style: 'narrow' });
/** "2h ago"-style age of a date, 'never' for null. */
export function ago(d: Date | null, now = Date.now()) {
	if (!d) return 'never';
	const s = (d.getTime() - now) / 1000;
	for (const [unit, n] of [
		['day', 86_400],
		['hour', 3_600],
		['minute', 60]
	] as const)
		if (Math.abs(s) >= n) return rtf.format(Math.round(s / n), unit);
	return 'just now';
}

const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
export function formatBytes(n: number) {
	const i = n > 0 ? Math.min(Math.floor(Math.log(n) / Math.log(1024)), units.length - 1) : 0;
	return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${units[i]}`;
}

/** Time between two PocketBase dates, like "41s" or "3m 12s". */
export function duration(from: string, to: string) {
	const sec = Math.max(
		0,
		Math.round(((pbDate(to)?.getTime() ?? 0) - (pbDate(from)?.getTime() ?? 0)) / 1000)
	);
	if (sec < 60) return `${sec}s`;
	if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`;
	return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
}

/** A signed size change, like "+1.2 GB" or "−300.0 MB". */
export const formatDelta = (n: number) =>
	n === 0 ? '±0 B' : `${n > 0 ? '+' : '−'}${formatBytes(Math.abs(n))}`;
