import { expect, test } from 'vitest';
import type { EnvironmentInfo } from '#lib/api/types.ts';
import { machineDetails, machineName, machineSize } from './machine.ts';

function env(e: Partial<EnvironmentInfo>): EnvironmentInfo {
	return {
		id: 'dc4942fac865',
		machine: 'dc4942fac865',
		name: null,
		machineType: null,
		cpu: null,
		cores: null,
		memoryBytes: null,
		os: null,
		arch: null,
		nodes: 1,
		osVersion: null,
		kernel: null,
		disk: null,
		note: null,
		...e
	};
}

// The machine of benchmark.lynxdb.org, as its runs record it.
const live = env({
	machine: '32vcpu-128gb',
	name: '32vcpu-128gb',
	cpu: 'Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz',
	cores: 32,
	memoryBytes: 132908986368,
	os: 'linux',
	arch: 'amd64',
	disk: 'gp3 1000 GB, 16000 IOPS, 1000 MB/s',
	note: 'AWS m6i.8xlarge, eu-north-1'
});

test('the live machine is named by its note, with vCPUs and memory', () => {
	expect(machineName(live)).toBe('AWS m6i.8xlarge, eu-north-1');
	expect(machineSize(live)).toBe('32 vCPU · 124 GiB');
	expect(machineDetails(live)).toEqual([
		['Environment', '32vcpu-128gb, ID dc4942fac865'],
		['CPU', 'Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz'],
		['Platform', 'linux/amd64'],
		['Disk', 'gp3 1000 GB, 16000 IOPS, 1000 MB/s'],
		['Note', 'AWS m6i.8xlarge, eu-north-1']
	]);
});

test('a machine type names the machine and makes its cores vCPUs', () => {
	const graviton = env({
		machineType: 'c8g.4xlarge',
		cores: 16,
		memoryBytes: 33285996544,
		os: 'linux',
		arch: 'arm64',
		disk: 'gp2 500 GB'
	});
	expect(machineName(graviton)).toBe('c8g.4xlarge');
	expect(machineSize(graviton)).toBe('16 vCPU · 31 GiB');
	expect(machineDetails(graviton).map(([t]) => t)).toEqual([
		'Environment',
		'Machine type',
		'Platform',
		'Disk'
	]);
});

test('without a type, note or name the ID names the machine; parts not recorded are left out', () => {
	const laptop = env({ cores: 12, memoryBytes: 25769803776 });
	expect(machineName(laptop)).toBe('dc4942fac865');
	expect(machineSize(laptop)).toBe('12 cores · 24 GiB');
	expect(machineName(env({ name: 'bench-1' }))).toBe('bench-1');
	expect(machineSize(env({}))).toBe('');
	expect(machineDetails(env({}))).toEqual([['Environment', 'dc4942fac865']]);
});
