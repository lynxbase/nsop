import { error } from '@sveltejs/kit';
import { parseBenchmarkPath } from '#lib/url.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ params }) => {
	const bench = parseBenchmarkPath(params.path);
	if (!bench) error(404, `Not a benchmark path: ${params.path}`);
	return { ref: params.ref, pkg: bench.pkg, name: bench.name };
};
