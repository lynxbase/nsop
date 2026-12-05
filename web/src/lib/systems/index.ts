// Which suites the store has. A suite compares a project with other systems
// on one set of queries (docs/suites.md). nsop has no pipeline for suite
// results yet, so no store has one, and a build leaves the fixture out: the
// dynamic import below is its only way in, and the build drops it because
// the condition is false there. The dev server started with
// VITE_SUITES_FIXTURE=1 answers with the fixture, so that the Systems and
// Query screens can be seen.

export type StoreSuites = typeof import('./suites.ts');

const fixture = import.meta.env.DEV && import.meta.env.VITE_SUITES_FIXTURE === '1';

/**
 * The suites of the store with the screens and figures drawn from them; null
 * when it has none. The root layout asks once and passes the answer to every
 * page as page.data.suites.
 */
export function storeSuites(): Promise<StoreSuites | null> {
	return fixture ? import('./suites.ts') : Promise.resolve(null);
}
