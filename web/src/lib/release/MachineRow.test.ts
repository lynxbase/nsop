import { render } from 'svelte/server';
import { expect, test } from 'vitest';
import type { RunDetail, RunRef } from '#lib/api/types.ts';
import MachineRow from './MachineRow.svelte';

function ref(machineKey: string, ref: string): RunRef {
	return {
		id: ref,
		ref,
		kind: 'release',
		version: '1.1.0',
		label: '1.1.0',
		commit: '302d4490',
		shortCommit: '302d449',
		branch: null,
		date: '2026-11-15T10:00:00Z',
		status: 'ok',
		repo: 'acme/toy',
		machineKey
	};
}

function detail(...keys: string[]): RunDetail {
	const runs = keys.map((k, i) => ref(k, i === 0 ? '1.1.0' : `id-${k}`));
	return {
		run: runs[0],
		machines: runs.map((r) => ({
			machine: { key: r.machineKey, label: r.machineKey, spec: null },
			run: r
		}))
	} as unknown as RunDetail;
}

const body = (d: RunDetail) =>
	render(MachineRow, { props: { detail: d } }).body.replace(/<!--[^]*?-->/g, '');

test('a revision run on one machine has no machine row', () => {
	expect(body(detail('32vcpu-128gb'))).toBe('');
});

test('a revision run on two machines has their chips and a compare link, without label or sentence', () => {
	const html = body(detail('32vcpu-128gb', 'c8g.4xlarge'));
	expect(html).toContain('role="group" aria-label="Machine"');
	expect(
		[...html.matchAll(/<a class="tg[^"]*"[^>]*>\s*([^<]*?)\s*<\/a>/g)].map((m) => m[1])
	).toEqual(['32vcpu-128gb', 'c8g.4xlarge']);
	expect(html).toContain('href="/r/1.1.0?machine=c8g.4xlarge"');
	expect(html).toContain('href="/compare?base=id-c8g.4xlarge&amp;head=1.1.0"');
	const text = html
		.replace(/<[^>]+>/g, ' ')
		.replace(/\s+/g, ' ')
		.trim();
	expect(text).toBe('32vcpu-128gb c8g.4xlarge Compare with c8g.4xlarge');
});
