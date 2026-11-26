import { ClientResponseError } from 'pocketbase';

/** A failed save as messages per field (PocketBase validation), or one under `form` for anything else. */
export function fieldErrors(err: unknown): Record<string, string> {
	const data =
		err instanceof ClientResponseError
			? ((err.response as { data?: Record<string, { message: string }> }).data ?? {})
			: {};
	const fields = Object.fromEntries(Object.entries(data).map(([k, v]) => [k, v.message]));
	return Object.keys(fields).length
		? fields
		: { form: err instanceof Error ? err.message : String(err) };
}
