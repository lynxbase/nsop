// How the site describes the machine a run measured on.

import type { EnvironmentInfo, Repository } from '#lib/api/types.ts';
import { formatBytes } from '#lib/format.ts';

/** The environment of the newest run of each environment of the repositories, by ID. */
export function environmentsOf(repos: readonly Repository[]): Map<string, EnvironmentInfo> {
	return new Map(repos.flatMap((r) => r.environments.map((e) => [e.id, e.environment] as const)));
}

/** The machine of an environment as the Machine column names it; the ID when unknown. */
export function environmentName(repos: readonly Repository[], id: string): string {
	const env = environmentsOf(repos).get(id);
	return env ? machineName(env) : id;
}

/** The facts the environment ID is made of, and the others, one per line, for a title. */
export function environmentFacts(env: EnvironmentInfo): string {
	return [
		env.name && `name ${env.name}`,
		env.machineType && `machine type ${env.machineType}`,
		env.cpu && `CPU ${env.cpu}`,
		env.cores !== null && `${env.cores} cores`,
		env.memoryBytes !== null && `memory ${formatBytes(env.memoryBytes, 0)}`,
		env.os && env.arch && `${env.os}/${env.arch}`,
		env.nodes > 1 && `${env.nodes} nodes`,
		env.osVersion,
		env.kernel && `kernel ${env.kernel}`,
		env.disk && `disk ${env.disk}`,
		env.note
	]
		.filter((s) => s)
		.join('\n');
}

/**
 * The machine as a person names it: the machine type, else the runner's
 * note ("AWS m6i.8xlarge, eu-north-1"), else the environment name, else its ID.
 */
export function machineName(env: EnvironmentInfo): string {
	return env.machineType || env.note || env.name || env.id;
}

/**
 * Its CPUs and memory, the parts recorded: "32 vCPU · 124 GiB". CPUs are
 * vCPUs when the environment names a machine type, or a name that says vCPU.
 */
export function machineSize(env: EnvironmentInfo): string {
	const vcpu = env.machineType !== null || /vcpu/i.test(env.name ?? '');
	return [
		env.cores !== null && `${env.cores} ${vcpu ? 'vCPU' : 'cores'}`,
		env.memoryBytes !== null && formatBytes(env.memoryBytes, 0)
	]
		.filter((s) => s)
		.join(' · ');
}

/** The rest of what the environment records, as term and value, for the details of a machine. */
export function machineDetails(env: EnvironmentInfo): [string, string][] {
	const rows: [string, string | null | false][] = [
		['Environment', env.name ? `${env.name}, ID ${env.id}` : env.id],
		['Machine type', env.machineType],
		['CPU', env.cpu],
		['Platform', env.os && env.arch && `${env.os}/${env.arch}`],
		['Disk', env.disk],
		['Note', env.note]
	];
	return rows.filter((r): r is [string, string] => !!r[1]);
}
