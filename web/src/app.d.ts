// See https://svelte.dev/docs/kit/types#app.d.ts
import type { StoreSuites } from '#lib/systems/index.ts';

declare global {
	namespace App {
		// interface Error {}
		interface PageData {
			/** The suites of the store, from the root layout; null when it has none. */
			suites: StoreSuites | null;
		}
		// interface PageState {}
	}
	interface ImportMetaEnv {
		/** "1" shows the suites of the fixture on the dev server (lib/systems/index.ts). */
		readonly VITE_SUITES_FIXTURE?: string;
	}
}

export {};
