import { render } from 'svelte/server';
import { expect, test, vi } from 'vitest';
import type { RepoMachine } from '#lib/api/types.ts';
import MachineChooser from './MachineChooser.svelte';
import type { MachineView } from './runs.ts';

// The chips are links that set the machine parameter of the page's URL.
vi.mock('$app/state', () => ({ page: { url: new URL('http://localhost/?show=nightly') } }));

const machine = (key: string, runs: number) => ({ key, label: key, runs }) as RepoMachine;

test('one machine renders nothing', () => {
	const view: MachineView = { machines: [], selected: null, fallback: null, shows: () => true };
	expect(render(MachineChooser, { props: { view } }).body.replace(/<!--[^]*?-->/g, '')).toBe('');
});

test('two machines render a named group of chips with their runs in the title', () => {
	const view: MachineView = {
		machines: [machine('32vcpu-128gb', 3), machine('c8g.4xlarge', 1)],
		selected: 'c8g.4xlarge',
		fallback: 'c8g.4xlarge',
		shows: () => true
	};
	const html = render(MachineChooser, { props: { view } }).body.replace(/<!--[^]*?-->/g, '');
	expect(html).toContain('role="group" aria-label="Machine"');
	const chips = [...html.matchAll(/<a [^>]*title="([^"]*)"[^>]*>\s*([^<]*?)\s*<\/a>/g)];
	expect(html).toContain('href="/?show=nightly&amp;machine=32vcpu-128gb"');
	expect(chips.map((m) => [m[2], m[1]])).toEqual([
		['32vcpu-128gb', '3 runs'],
		['c8g.4xlarge', '1 run']
	]);
});
