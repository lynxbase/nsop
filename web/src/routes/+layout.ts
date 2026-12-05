import { storeSuites } from '#lib/systems/index.ts';
import type { LayoutLoad } from './$types';

// A single-page app: the Go binary serves index.html for every route and the
// client renders everything.
export const ssr = false;
export const prerender = false;

export const load: LayoutLoad = async () => ({ suites: await storeSuites() });
