// Which suites the store has. A suite compares a project with other systems
// on one set of queries (docs/suites.md). The root layout asks once and
// passes the answer to every page as page.data.suites.

import { getSuites } from '#lib/api/client.ts';
import type { SuiteInfo, SuiteRepository } from '#lib/api/types.ts';

/**
 * The repositories with suite results, most recently measured first; null
 * when the store has none. A failed request counts as none: the screens
 * that ask for suite data then show the error of their own request.
 */
export async function storeSuites(): Promise<SuiteRepository[] | null> {
	try {
		const { repositories } = await getSuites();
		return repositories.length > 0 ? repositories : null;
	} catch {
		return null;
	}
}

/**
 * The repository and suite a Systems path names. Without repo, the first
 * repository with the suite, as the server picks the most recently measured
 * one; without a suite key, that repository's first suite. Slugs are
 * compared without regard to case. Null when nothing matches.
 */
export function findSuite(
	repos: SuiteRepository[],
	repo: string,
	key: string | undefined
): { repo: SuiteRepository; suite: SuiteInfo } | null {
	const candidates = repo
		? repos.filter((r) => r.repo.toLowerCase() === repo.toLowerCase())
		: repos;
	for (const r of candidates) {
		const suite = key === undefined ? r.suites[0] : r.suites.find((s) => s.key === key);
		if (suite) return { repo: r, suite };
	}
	return null;
}
