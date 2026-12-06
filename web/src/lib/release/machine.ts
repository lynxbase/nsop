// How the site describes the machine a run measured on.

import type { EnvironmentInfo } from '#lib/api/types.ts';
import { formatBytes } from '#lib/format.ts';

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
