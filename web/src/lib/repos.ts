// The repositories of the store as the root layout lists them.

import type { Repository } from '#lib/api/types.ts';

/** Slugs are compared without regard to case; a missing slug matches none. */
export function sameSlug(a: string | null | undefined, b: string | null | undefined): boolean {
	return !!a && !!b && a.toLowerCase() === b.toLowerCase();
}

/** The repository with this slug; undefined for an empty or unknown one. */
export function findRepository(repos: readonly Repository[], slug: string): Repository | undefined {
	return slug ? repos.find((r) => sameSlug(r.slug, slug)) : undefined;
}
