// See https://svelte.dev/docs/kit/types#app.d.ts
import type { Repository, SuiteRepository } from '#lib/api/types.ts';

declare global {
	namespace App {
		// interface Error {}
		interface PageData {
			/** The repositories with suite results, from the root layout; null when the store has none. */
			suites: SuiteRepository[] | null;
			/** Every repository with runs, most recently active first, from the root layout. */
			repositories: Repository[];
		}
		// interface PageState {}
	}
}

export {};
