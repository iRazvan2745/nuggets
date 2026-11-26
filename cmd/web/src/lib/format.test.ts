import { describe, expect, test } from 'vite-plus/test';
import type { Instance } from './pb/types';
import { ago, duration, formatBytes, formatDelta, isOnline, isOutdated, pbDate } from './format';

describe('format', () => {
	test('formatBytes', () => {
		expect(formatBytes(0)).toBe('0 B');
		expect(formatBytes(1023)).toBe('1023 B');
		expect(formatBytes(1536)).toBe('1.5 KB');
		expect(formatBytes(5 * 1024 ** 3)).toBe('5.0 GB');
	});
	test('isOnline', () => {
		const now = Date.parse('2026-01-02T03:10:00Z');
		const at = (s: string) => ({ lastHealthCheckAt: s }) as Instance;
		expect(isOnline(at('2026-01-02 03:09:00.000Z'), now)).toBe(true);
		expect(isOnline(at('2026-01-02 03:07:00.000Z'), now)).toBe(false);
		expect(isOnline(at(''), now)).toBe(false);
	});
	test('isOutdated', () => {
		const w = (version: string, lastHealthCheckAt = '2026-01-02 03:09:00.000Z') =>
			({ version, lastHealthCheckAt }) as Instance;
		expect(isOutdated(w('2026.11-3'), '2026.11-4')).toBe(true);
		expect(isOutdated(w('2026.11-30'), '2026.12-1')).toBe(true); // month beats build number
		expect(isOutdated(w('2026.11-10'), '2026.11-9')).toBe(false); // numeric, not string order
		expect(isOutdated(w('2026.11-4'), '2026.11-4')).toBe(false);
		expect(isOutdated(w(''), '2026.11-4')).toBe(true); // too old to report
		expect(isOutdated(w('', ''), '2026.11-4')).toBe(false); // never connected
		expect(isOutdated(w('dev'), '2026.11-4')).toBe(false);
		expect(isOutdated(w('2026.11-3'), 'dev')).toBe(false);
		expect(isOutdated(w('2026.11-3'), undefined)).toBe(false); // hub version not loaded yet
	});
	test('ago', () => {
		const now = Date.parse('2026-01-02T03:10:00Z');
		expect(ago(null, now)).toBe('never');
		expect(ago(new Date(now - 30_000), now)).toBe('just now');
		expect(ago(new Date(now - 2 * 3_600_000), now)).toMatch(/2.*ago/);
		expect(ago(new Date(now - 3 * 86_400_000), now)).toMatch(/3.*ago/);
	});
	test('pbDate', () => {
		expect(pbDate('')).toBeNull();
		expect(pbDate('2026-01-02 03:04:05.000Z')?.toISOString()).toBe('2026-01-02T03:04:05.000Z');
	});
});

test('duration', () => {
	const at = (s: number) => new Date(Date.UTC(2026, 0, 1, 0, 0, s)).toISOString().replace('T', ' ');
	expect(duration(at(0), at(41))).toBe('41s');
	expect(duration(at(0), at(192))).toBe('3m 12s');
	expect(duration(at(0), at(3 * 3600 + 120))).toBe('3h 2m');
	expect(duration(at(10), at(0))).toBe('0s');
});

test('formatDelta', () => {
	expect(formatDelta(0)).toBe('±0 B');
	expect(formatDelta(1536)).toBe('+1.5 KB');
	expect(formatDelta(-2048)).toBe('−2.0 KB');
});
