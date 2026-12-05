/** The systems suites in tab order; the first is shown at /systems. */
export const suites = [
	{ key: 'jsonbench', label: 'JSONBench' },
	{ key: 'clickbench', label: 'ClickBench' },
	{ key: 'logbench', label: 'LogBench' },
	{ key: 'searchbench', label: 'SearchBench' }
];

export function suiteLabel(key: string): string {
	return suites.find((s) => s.key === key)?.label ?? key;
}
