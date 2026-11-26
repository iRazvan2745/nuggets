import PocketBase from 'pocketbase';
import type { TypedPocketBase } from './types';

/** Browser client for the PocketBase that serves this app; auth persists in localStorage. */
export const pb: TypedPocketBase = new PocketBase('/');
// TanStack Query runs parallel requests; the SDK would otherwise cancel duplicates.
pb.autoCancellation(false);
// An expired or revoked session answers 401; forget it so the app layout sends the user to /login.
pb.afterSend = (response, data: unknown) => {
	if (response.status === 401) pb.authStore.clear();
	return data;
};

export function isSuperuser(pb: TypedPocketBase): boolean {
	return pb.authStore.isValid && pb.authStore.isSuperuser;
}

export async function login(pb: TypedPocketBase, email: string, password: string) {
	return pb.collection('_superusers').authWithPassword(email, password);
}
