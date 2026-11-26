// kopia's connect token (`kopia repository status -t -s`): base64url, unpadded, of
// {"version":"1","storage":{"type":…,"config":…},"password":…}. See kopia's repo/token.go.

export interface Token {
	storage: { type: string; config: Record<string, unknown> };
	password: string;
}

export function encodeToken({ storage, password }: Token): string {
	const bytes = new TextEncoder().encode(JSON.stringify({ version: '1', storage, password }));
	return btoa(String.fromCharCode(...bytes))
		.replaceAll('+', '-')
		.replaceAll('/', '_')
		.replace(/=+$/, '');
}

/** The token's contents, or null if it isn't one. */
export function decodeToken(token: string): Token | null {
	try {
		const bin = atob(token.trim().replaceAll('-', '+').replaceAll('_', '/'));
		const t = JSON.parse(
			new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)))
		) as {
			version?: unknown;
			storage?: { type?: unknown; config?: Record<string, unknown> };
			password?: unknown;
		};
		if (t.version !== '1' || typeof t.storage?.type !== 'string') return null;
		return {
			storage: { type: t.storage.type, config: t.storage.config ?? {} },
			password: typeof t.password === 'string' ? t.password : ''
		};
	} catch {
		return null;
	}
}

/** kopia wants a bare host[:port] plus a TLS flag; people paste URLs. */
export function parseEndpoint(url: string): { endpoint: string; doNotUseTLS: boolean } {
	const m = /^(https?):\/\//i.exec(url.trim());
	const endpoint = url
		.trim()
		.slice(m ? m[0].length : 0)
		.replace(/\/+$/, '');
	return { endpoint, doNotUseTLS: m?.[1].toLowerCase() === 'http' };
}

export function endpointURL(config: Record<string, unknown>): string {
	const e = config.endpoint;
	return typeof e === 'string' && e ? `${config.doNotUseTLS ? 'http' : 'https'}://${e}` : '';
}
