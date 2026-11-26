import { describe, expect, test } from 'vite-plus/test';
import { decodeToken, encodeToken, endpointURL, parseEndpoint } from './kopia-token';

describe('kopia token', () => {
	test('round trips, unpadded base64url, non-ASCII password', () => {
		const t = {
			storage: { type: 's3', config: { bucket: 'b', endpoint: 'x:9000' } },
			password: 'pässwörd?>>'
		};
		const s = encodeToken(t);
		expect(s).toMatch(/^[A-Za-z0-9_-]+$/);
		expect(decodeToken(s)).toEqual(t);
	});
	test('decodes a token kopia made', () => {
		// from repo.EncodeToken("12345678", filesystem /tmp/r)
		const s = btoa(
			'{"version":"1","storage":{"type":"filesystem","config":{"path":"/tmp/r"}},"password":"12345678"}'
		).replaceAll('=', '');
		expect(decodeToken(s)).toEqual({
			storage: { type: 'filesystem', config: { path: '/tmp/r' } },
			password: '12345678'
		});
	});
	test('rejects junk', () => {
		expect(decodeToken('not a token')).toBeNull();
		expect(decodeToken(btoa('{"version":"2"}'))).toBeNull();
	});
	test('endpoints', () => {
		expect(parseEndpoint(' https://s3.example.com/ ')).toEqual({
			endpoint: 's3.example.com',
			doNotUseTLS: false
		});
		expect(parseEndpoint('HTTP://minio:9000')).toEqual({
			endpoint: 'minio:9000',
			doNotUseTLS: true
		});
		expect(parseEndpoint('s3.amazonaws.com')).toEqual({
			endpoint: 's3.amazonaws.com',
			doNotUseTLS: false
		});
		expect(endpointURL({ endpoint: 'minio:9000', doNotUseTLS: true })).toBe('http://minio:9000');
		expect(endpointURL({})).toBe('');
	});
});
