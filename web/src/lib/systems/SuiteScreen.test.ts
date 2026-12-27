import { render } from 'svelte/server';
import { expect, test, vi } from 'vitest';
import type { SuiteInfo, SuiteRepository } from '#lib/api/types.ts';
import SuiteScreen from './SuiteScreen.svelte';

const { page } = vi.hoisted(() => ({ page: { url: new URL('https://example.test/') } }));
vi.mock('$app/state', () => ({ page }));

function screen(scoring: SuiteInfo['scoring'], search = '?scale=10b') {
	const suite: SuiteInfo = {
		key: scoring,
		title: scoring,
		dataset: null,
		methodology: null,
		defaultScale: '1b',
		scoring,
		scales: [{ key: '10b', rows: 10_000_000_000 }],
		machines: [],
		queries: []
	};
	const repo: SuiteRepository = { repo: 'lynxbase/lynxdb', system: null, suites: [suite] };
	page.url = new URL(`https://example.test/systems/${scoring}${search}`);
	const { body } = render(SuiteScreen, { props: { repo, repos: [repo], suite } });
	return body.replace(/<!--[^]*?-->/g, '');
}

test('SearchBench links keep cold explicit and omit the default hot metric', () => {
	const html = screen('searchbench');
	expect(html).toMatch(
		/href="\/systems\/searchbench\?scale=10b&amp;metric=cold"[^>]*>Cold run<\/a>/
	);
	expect(html).toMatch(
		/href="\/systems\/searchbench\?scale=10b" aria-current="true"[^>]*>Hot run<\/a>/
	);
	const cold = screen('searchbench', '?scale=10b&metric=cold');
	expect(cold).toMatch(
		/href="\/systems\/searchbench\?scale=10b&amp;metric=cold" aria-current="true"[^>]*>Cold run<\/a>/
	);
	expect(cold).toMatch(/href="\/systems\/searchbench\?scale=10b"[^>]*>Hot run<\/a>/);
});

test.each(['clickbench', 'jsonbench', 'nsop'] as const)(
	'%s omits the combined default',
	(scoring) => {
		const html = screen(scoring);
		expect(html).toMatch(
			new RegExp(`href="/systems/${scoring}\\?scale=10b" aria-current="true"[^>]*>Combined</a>`)
		);
		expect(html).toMatch(
			new RegExp(`href="/systems/${scoring}\\?scale=10b&amp;metric=cold"[^>]*>Cold run</a>`)
		);
	}
);
