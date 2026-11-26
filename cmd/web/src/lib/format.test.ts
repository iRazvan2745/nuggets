import { describe, expect, test } from 'vite-plus/test';
import type { Instance } from './pb/types';
import { formatBytes, isOnline, pbDate } from './format';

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
	test('pbDate', () => {
		expect(pbDate('')).toBeNull();
		expect(pbDate('2026-01-02 03:04:05.000Z')?.toISOString()).toBe('2026-01-02T03:04:05.000Z');
	});
});
