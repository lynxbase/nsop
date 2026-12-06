import { render } from 'svelte/server';
import { expect, test } from 'vitest';
import type { EnvironmentInfo } from '#lib/api/types.ts';
import MachineCell from './MachineCell.svelte';

const live: EnvironmentInfo = {
	id: 'dc4942fac865',
	machine: '32vcpu-128gb',
	name: '32vcpu-128gb',
	machineType: null,
	cpu: 'Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz',
	cores: 32,
	memoryBytes: 132908986368,
	os: 'linux',
	arch: 'amd64',
	nodes: 1,
	osVersion: 'Ubuntu 24.04.5 LTS',
	kernel: '7.0.0-1021-aws',
	disk: 'gp3 1000 GB, 16000 IOPS, 1000 MB/s',
	note: 'AWS m6i.8xlarge, eu-north-1'
};

const text = (html: string) => html.replace(/<!--[^]*?-->/g, '');

test('the cell names the machine with its CPUs and memory, the rest in its title and for screen readers', () => {
	const { body } = render(MachineCell, { props: { env: live, environmentId: live.id } });
	const html = text(body);
	expect(html).toContain('<span class="name');
	expect(html).toMatch(/>AWS m6i\.8xlarge, eu-north-1<\/span>/);
	expect(html).toMatch(/>· 32 vCPU · 124 GiB<\/span>/);
	expect(html).toContain(
		'title="Environment: 32vcpu-128gb, ID dc4942fac865\nCPU: Intel(R) Xeon(R)'
	);
	expect(html).toMatch(/<dt>Disk<\/dt>\s*<dd>gp3 1000 GB, 16000 IOPS, 1000 MB\/s<\/dd>/);
});

test('a machine whose environment is not known yet shows its ID', () => {
	const { body } = render(MachineCell, {
		props: { env: undefined, environmentId: 'dc4942fac865' }
	});
	expect(text(body)).toMatch(/>dc4942fac865<\/td>/);
});
