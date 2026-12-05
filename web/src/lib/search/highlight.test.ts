import { describe, expect, test } from 'vitest';
import { segments, wordRanges } from './highlight.ts';

const bold = (text: string, ranges: [number, number][]) =>
	segments(text, ranges)
		.map((s) => (s.bold ? `[${s.text}]` : s.text))
		.join('');

describe('segments', () => {
	test('merges overlapping and touching ranges in any order', () => {
		expect(
			bold('HashSet128Add', [
				[7, 10],
				[0, 4],
				[3, 7]
			])
		).toBe('[HashSet128]Add');
		expect(
			bold('HashSet128Add', [
				[10, 13],
				[0, 4]
			])
		).toBe('[Hash]Set128[Add]');
	});

	test('cuts ranges to the text and drops empty ones', () => {
		expect(
			bold('span', [
				[2, 9],
				[1, 1]
			])
		).toBe('sp[an]');
		expect(bold('span', [])).toBe('span');
	});
});

describe('wordRanges', () => {
	test('marks every occurrence of a word ignoring case, and the first match of re:', () => {
		const text = 'JSONBench Q3 · match_phrase(text, "Phrase")';
		expect(bold(text, wordRanges(text, { terms: ['phrase'], filters: [] }))).toBe(
			'JSONBench Q3 · match_[phrase](text, "[Phrase]")'
		);
		expect(
			bold(text, wordRanges(text, { terms: [], filters: [{ key: 're', value: 'Q\\d' }] }))
		).toBe('JSONBench [Q3] · match_phrase(text, "Phrase")');
	});

	test('ignores an invalid expression', () => {
		expect(wordRanges('a(b', { terms: [], filters: [{ key: 're', value: '(' }] })).toEqual([]);
	});
});
