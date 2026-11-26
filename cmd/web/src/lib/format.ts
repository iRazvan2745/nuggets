import type { Instance } from './pb/types';

/** PocketBase dates look like '2006-01-02 15:04:05.000Z'; '' becomes null. */
export const pbDate = (s: string) => (s ? new Date(s.replace(' ', 'T')) : null);

/** Workers poll every 30s, so a check within 2 minutes means the worker is up. */
export const isOnline = (i: Instance, now = Date.now()) =>
	now - (pbDate(i.lastHealthCheckAt)?.getTime() ?? 0) < 2 * 60_000;

const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
export function formatBytes(n: number) {
	const i = n > 0 ? Math.min(Math.floor(Math.log(n) / Math.log(1024)), units.length - 1) : 0;
	return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${units[i]}`;
}
