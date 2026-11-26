import PocketBase from 'pocketbase';
import type { TypedPocketBase } from './types';

/** Browser client for the PocketBase that serves this app; auth persists in localStorage. */
export const pb: TypedPocketBase = new PocketBase('/');
// TanStack Query runs parallel requests; the SDK would otherwise cancel duplicates.
pb.autoCancellation(false);

export function isSuperuser(pb: TypedPocketBase): boolean {
	return pb.authStore.isValid && pb.authStore.isSuperuser;
}

export async function login(pb: TypedPocketBase, email: string, password: string) {
	return pb.collection('_superusers').authWithPassword(email, password);
}
