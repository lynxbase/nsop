import { error } from '@sveltejs/kit';
import { findSuite } from '#lib/systems/index.ts';
import { param } from '#lib/url.ts';
import type { PageLoad } from './$types';

// /systems, /systems/{suite} and /systems/{suite}/{query}. Without suites
// every path under /systems shows the same note, so a link to a suite from
// elsewhere still says why there is nothing. The screens ask the server for
// their figures; this only resolves the names in the path.
export const load: PageLoad = async ({ params, parent, url }) => {
	const { suites } = await parent();
	if (!suites) return { suites, found: null, query: null };
	const [key, ...rest] = params.path.split('/').filter((s) => s);
	const repo = param.string(url, 'repo');
	const found = findSuite(suites, repo, key);
	if (!found) {
		error(
			404,
			key
				? `No suite is called ${key}${repo ? ` in ${repo}` : ''}.`
				: `${repo} has no suite results.`
		);
	}
	if (rest.length === 0) return { suites, found, query: null };
	const query = rest.length === 1 ? found.suite.queries.find((q) => q.key === rest[0]) : undefined;
	if (!query) error(404, `${found.suite.title} has no query ${rest.join('/')}.`);
	return { suites, found, query };
};
