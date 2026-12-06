// Bold parts of a search result's name: the matched ranges the API returns,
// and the same computed here for systems results, which the API does not
// search.

import type { MatchRange } from '#lib/api/types.ts';

export interface Segment {
	text: string;
	bold: boolean;
}

/**
 * Splits text into plain and bold segments. Ranges are [start, end) in
 * UTF-16 units, in any order; overlapping and touching ranges are merged and
 * ranges outside the text are cut to it.
 */
export function segments(text: string, ranges: readonly MatchRange[]): Segment[] {
	const sorted = ranges
		.map(([a, b]): MatchRange => [Math.max(0, a), Math.min(text.length, b)])
		.filter(([a, b]) => a < b)
		.sort((x, y) => x[0] - y[0]);
	const merged: MatchRange[] = [];
	for (const r of sorted) {
		const last = merged[merged.length - 1];
		if (last && r[0] <= last[1]) last[1] = Math.max(last[1], r[1]);
		else merged.push([r[0], r[1]]);
	}
	const out: Segment[] = [];
	let at = 0;
	for (const [a, b] of merged) {
		if (a > at) out.push({ text: text.slice(at, a), bold: false });
		out.push({ text: text.slice(a, b), bold: true });
		at = b;
	}
	if (at < text.length) out.push({ text: text.slice(at), bold: false });
	return out;
}

/**
 * The ranges of text that a query's words and re: filters match, as the
 * systems search matches them: every occurrence of a word, ignoring case, and
 * the first match of each regular expression, which minds case. An invalid
 * expression matches nothing.
 */
export function wordRanges(
	text: string,
	parsed: { terms: string[]; filters: { key: string; value: string }[] }
): MatchRange[] {
	const out: MatchRange[] = [];
	const lower = text.toLowerCase();
	for (const term of parsed.terms) {
		const t = term.toLowerCase();
		if (t === '') continue;
		for (let i = lower.indexOf(t); i >= 0; i = lower.indexOf(t, i + t.length)) {
			out.push([i, i + t.length]);
		}
	}
	for (const f of parsed.filters) {
		if (f.key !== 're') continue;
		let re: RegExp;
		try {
			re = new RegExp(f.value);
		} catch {
			continue;
		}
		const m = re.exec(text);
		if (m && m[0] !== '') out.push([m.index, m.index + m[0].length]);
	}
	return out;
}
