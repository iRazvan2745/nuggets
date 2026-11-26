import type { TypedPocketBase } from './types';

export function listInstances(pb: TypedPocketBase) {
	return pb.collection('instances').getFullList({ sort: 'name' });
}

export function getInstance(pb: TypedPocketBase, id: string) {
	return pb.collection('instances').getOne(id);
}

export function listRepositories(pb: TypedPocketBase) {
	return pb.collection('repositories').getFullList({ sort: 'name' });
}

export function getRepository(pb: TypedPocketBase, id: string) {
	return pb.collection('repositories').getOne(id);
}

/** Plans with instances and repository expanded, optionally only those one instance runs. */
export function listPlans(pb: TypedPocketBase, instanceId?: string) {
	return pb.collection('plans').getFullList({
		sort: 'name',
		expand: 'instances,repository',
		// instances.id, not instances: a bare multi-relation ?= matches nothing
		filter: instanceId ? pb.filter('instances.id ?= {:id}', { id: instanceId }) : ''
	});
}

export function getPlan(pb: TypedPocketBase, id: string) {
	return pb.collection('plans').getOne(id, { expand: 'instances,repository' });
}

/** Newest runs first, paginated (runs grow forever), optionally only one plan's or instance's. */
export function listRuns(
	pb: TypedPocketBase,
	opts: { plan?: string; instance?: string; page?: number; perPage?: number } = {}
) {
	const { plan, instance, page = 1, perPage = 50 } = opts;
	return pb.collection('runs').getList(page, perPage, {
		sort: '-startedAt',
		expand: 'plan,instance',
		filter: [
			plan && pb.filter('plan = {:plan}', { plan }),
			instance && pb.filter('instance = {:instance}', { instance })
		]
			.filter(Boolean)
			.join(' && ')
	});
}
