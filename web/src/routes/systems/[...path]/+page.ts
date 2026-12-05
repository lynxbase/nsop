import { error } from '@sveltejs/kit';
import type { PageLoad } from './$types';

// /systems, /systems/{suite} and /systems/{suite}/{query}. Without suites
// every path under /systems shows the same note, so a link to a suite from
// elsewhere still says why there is nothing.
export const load: PageLoad = async ({ params, parent }) => {
	const { suites } = await parent();
	if (!suites) return { suites };
	const [key = suites.defaultSuite, ...rest] = params.path.split('/').filter((s) => s);
	const suite = suites.findSuite(key);
	if (!suite) error(404, `No suite is called ${key}.`);
	if (rest.length === 0) return { suites, suite, query: null };
	const query = rest.length === 1 ? suites.findQuery(suite, rest[0]) : undefined;
	if (!query) error(404, `${suite.label} has no query ${rest.join('/')}.`);
	return { suites, suite, query };
};
