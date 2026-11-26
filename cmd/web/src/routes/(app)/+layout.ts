import { redirect } from '@sveltejs/kit';
import { isSuperuser, pb } from '#lib/pb/superuser.ts';

export const load = () => {
	if (!isSuperuser(pb)) redirect(307, '/login');
};
