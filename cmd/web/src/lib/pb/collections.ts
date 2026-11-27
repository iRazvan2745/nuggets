import type { FileEntry, PlanSchedule, Run, TypedPocketBase } from './types';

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
		skipTotal: true, // nothing shows the total, and counting every run gets slow as history grows
		filter: [
			plan && pb.filter('plan = {:plan}', { plan }),
			instance && pb.filter('instance = {:instance}', { instance })
		]
			.filter(Boolean)
			.join(' && ')
	});
}

export function getRun(pb: TypedPocketBase, id: string) {
	return pb.collection('runs').getOne(id, { expand: 'plan,instance,plan.repository' });
}

/** One directory of a run's snapshot, read live from the instance that made the run. */
export function listFiles(pb: TypedPocketBase, run: string, snapshot: string, path: string) {
	return pb.send<{ entries: FileEntry[] }>(`/api/nuggets/runs/${run}/files`, {
		query: { snapshot, path }
	});
}

/** Download URL for a file or folder (as zip) in a run's snapshot; links can't send auth headers, hence the file token. */
export async function downloadUrl(
	pb: TypedPocketBase,
	run: string,
	snapshot: string,
	path: string,
	type: 'file' | 'dir'
) {
	const token = await pb.files.getToken();
	return pb.buildURL(
		`/api/nuggets/runs/${run}/download?${new URLSearchParams({ snapshot, path, type, token }).toString()}`
	);
}

/** Starts a plan now on each of its connected instances. */
export function snapshotNow(pb: TypedPocketBase, plan: string) {
	return pb.send<{ started: string[]; offline: string[]; busy: string[] }>(
		`/api/nuggets/plans/${plan}/snapshot`,
		{
			method: 'POST'
		}
	);
}

/** The last successful run with a size of the same plan on the same instance, before this one. */
export async function previousRun(pb: TypedPocketBase, run: Run) {
	const list = await pb.collection('runs').getList(1, 1, {
		sort: '-startedAt',
		skipTotal: true,
		filter: pb.filter(
			"plan = {:plan} && instance = {:instance} && status = 'success' && size > 0 && startedAt < {:at}",
			{ plan: run.plan, instance: run.instance, at: run.startedAt }
		)
	});
	return list.items[0] ?? null;
}

/** Has the instance that made the run write a file or folder from its snapshot to its RESTORE_DIR. */
export function restoreOnInstance(
	pb: TypedPocketBase,
	run: string,
	snapshot: string,
	path: string
) {
	return pb.send<{ target: string }>(`/api/nuggets/runs/${run}/restore`, {
		method: 'POST',
		query: { snapshot, path },
		requestKey: null // several restores may run at once
	});
}

/** Each plan's next run and the online instances that missed its last two, by plan id. */
export function getSchedule(pb: TypedPocketBase) {
	return pb.send<Record<string, PlanSchedule>>('/api/nuggets/schedule', {});
}

/** Starts a repository health check on one of its instances; the results land on the repository. */
export function repositoryHealthNow(pb: TypedPocketBase, id: string) {
	return pb.send<{ instance: string }>(`/api/nuggets/repositories/${id}/health`, {
		method: 'POST'
	});
}

/** Stops a pending or running run; its end arrives over realtime. */
export function stopRun(pb: TypedPocketBase, id: string) {
	return pb.send(`/api/nuggets/runs/${id}/stop`, { method: 'POST' });
}

/** The hub's build, like 2026.11-3, or 'dev'. */
export async function hubVersion(pb: TypedPocketBase) {
	return (await pb.send<{ version: string }>('/api/nuggets/version', {})).version;
}

export function repositoryStatus(pb: TypedPocketBase, id: string) {
	return pb.send<{ initialized: boolean }>(`/api/nuggets/repositories/${id}/status`, {});
}

/** Creates the kopia repository in a repository's empty storage, through a connected worker. */
export function initRepository(pb: TypedPocketBase, id: string) {
	return pb.send<{ initialized: boolean }>(`/api/nuggets/repositories/${id}/init`, {
		method: 'POST'
	});
}
