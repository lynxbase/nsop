import { getRuns } from '#lib/api/client.ts';
import type { Repository } from '#lib/api/types.ts';
import { storeSuites } from '#lib/systems/index.ts';
import { setRepositoryCount, setSuiteRepositoryCount } from '#lib/url.ts';
import type { LayoutLoad } from './$types';

// A single-page app: the Go binary serves index.html for every route and the
// client renders everything.
export const ssr = false;
export const prerender = false;

// The repositories decide whether links carry repo, so they are known before
// any page renders. A failed request leaves the list empty: each page then
// shows the error of its own request.
export const load: LayoutLoad = async () => {
	const [suites, repositories] = await Promise.all([
		storeSuites(),
		getRuns().then(
			(r): Repository[] => r.repositories,
			(): Repository[] => []
		)
	]);
	setRepositoryCount(repositories.length);
	setSuiteRepositoryCount(suites?.length ?? 0);
	return { suites, repositories };
};
