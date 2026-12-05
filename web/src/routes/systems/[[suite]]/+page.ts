import { error } from '@sveltejs/kit';
import { findSuite } from '#lib/systems/compute.ts';
import { suites } from '#lib/systems/fixture.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ params }) => {
	const suite = findSuite(params.suite ?? suites[0].key);
	if (!suite) error(404, `No suite is called ${params.suite}.`);
	return { suite };
};
