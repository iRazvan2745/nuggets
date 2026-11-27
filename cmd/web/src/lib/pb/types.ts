import type PocketBase from 'pocketbase';
import type { RecordModel, RecordService } from 'pocketbase';

// Mirrors migrations/*.go; update both together.

export interface Instance extends RecordModel {
	name: string;
	token: string;
	lastHealthCheckAt: string; // '' until the worker first polls
	version: string; // the worker's build, like 2026.11-3; '' from workers older than version reporting
	created: string;
	updated: string;
}

export interface Repository extends RecordModel {
	name: string;
	connectToken: string;
	verifyFilesPercent: number; // share of files the daily verify downloads and checks; 0 checks only that data exists
	// the last health check (maintenance, verify, storage size), written by a worker without bumping `updated`
	healthAt: string; // '' until the first one
	healthError: string; // one line per failed step; '' when all went well
	storedSize: number; // bytes in storage, deduplicated and compressed; 0 until measured
	maintenanceOwner: string; // user@host that runs maintenance; nuggets@<instance id> when nuggets does
	created: string;
	updated: string;
}

export interface Plan extends RecordModel {
	name: string;
	instances: string[]; // every instance that runs this plan
	repository: string;
	paths: string[];
	schedule: string;
	paused: boolean; // the schedule doesn't fire; snapshot now still runs it
	catchUp: boolean; // run once after a worker restart if the schedule fired while it was down
	// kopia policy, set on every path; "" / false / [] inherit kopia's defaults
	ignore: string[];
	compression: string;
	ignoreFileErrors: boolean;
	ignoreDirErrors: boolean;
	oneFileSystem: boolean;
	// shell commands run around each run, only on workers with ALLOW_COMMANDS=true
	beforeCommand: string;
	afterCommand: string;
	keepLatest: number;
	keepHourly: number;
	keepDaily: number;
	keepWeekly: number;
	keepMonthly: number;
	keepAnnual: number;
	created: string;
	updated: string;
	expand?: { instances?: Instance[]; repository?: Repository };
}

export interface Run extends RecordModel {
	plan: string;
	instance: string; // which instance ran it
	status: 'pending' | 'running' | 'success' | 'failed'; // pending: asked for with snapshot now, not started
	snapshotId: string;
	size: number; // bytes, kopia's logical source size; 0 on failed and older runs
	fileCount: number;
	error: string;
	startedAt: string;
	finishedAt: string; // '' while pending or running
	steps: Step[] | null; // null on runs from before step tracking
	created: string;
	updated: string;
	expand?: { plan?: Plan; instance?: Instance };
}

export interface Collections {
	instances: Instance;
	repositories: Repository;
	plans: Plan;
	runs: Run;
}

/** PocketBase client whose `collection('plans')` etc. return typed records. */
export interface TypedPocketBase extends PocketBase {
	collection<K extends keyof Collections>(idOrName: K): RecordService<Collections[K]>;
	collection<M = RecordModel>(idOrName: string): RecordService<M>;
}

/** One timed stage of a run, as the worker reports it. */
export interface Step {
	kind: 'before' | 'path' | 'after';
	name: string; // the command or the path
	startedAt: string;
	finishedAt: string;
	error?: string;
	snapshotId?: string;
	size?: number;
	fileCount?: number;
	changedFiles?: number; // new or modified files; absent on older runs
	progress?: string; // kopia's latest progress line while a path snapshots
}

/** A plan's schedule as the hub works it out (GET /api/nuggets/schedule, by plan id). */
export interface PlanSchedule {
	next: string; // the next fire; '' when paused or none within a year
	overdue: { instance: string; lastRun: string }[]; // online instances that missed the last two runs
}

/** A directory entry from kopia's listing (GET /api/nuggets/runs/{id}/files). */
export interface FileEntry {
	name: string;
	type: string; // 'd' directory, 'f' file, 's' symlink, …
	size?: number;
	mtime: string;
	summ?: { size: number; files: number; dirs: number };
}
