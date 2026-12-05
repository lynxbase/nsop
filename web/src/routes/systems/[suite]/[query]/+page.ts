import { error } from '@sveltejs/kit';
import { findQuery, findSuite } from '#lib/systems/compute.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ params }) => {
	const suite = findSuite(params.suite);
	if (!suite) error(404, `No suite is called ${params.suite}.`);
	const query = findQuery(suite, params.query);
	if (!query) error(404, `${suite.label} has no query ${params.query}.`);
	return { suite, query };
};
