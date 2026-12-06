// Number, date and duration text as the site prints it. Inputs are in the
// API's base units (seconds, bytes, counts; 1 means 1% for percentages).

// --- benchstat ---------------------------------------------------------------

/**
 * A scale for a column of numbers, as golang.org/x/perf/benchunit.Scaler:
 * digits after the decimal point, the value of one prefix unit, the prefix.
 */
export interface Scaler {
	prec: number;
	factor: number;
	prefix: string;
}

interface Factor {
	factor: number;
	prefix: string;
	// Smallest values printed as 100.0, 10.00 and 1.000 of this factor.
	t100: number;
	t10: number;
	t1: number;
}

const siFactors: Factor[] = ['T', 'G', 'M', 'k', '', 'm', 'µ', 'n'].map((prefix, i) => {
	const exp = 12 - 3 * i;
	return {
		factor: 10 ** exp,
		prefix,
		t100: parseFloat(`99.995e${exp}`),
		t10: parseFloat(`9.9995e${exp}`),
		t1: parseFloat(`.99995e${exp}`)
	};
});

// Binary prefixes stop at the unit: "0.001 B/s" reads better than "1 /KiB/s".
// Values in [1000, 1024) of a factor print with the next smaller one.
const iecFactors: Factor[] = ['Ti', 'Gi', 'Mi', 'Ki', ''].map((prefix, i) => {
	const exp = 40 - 10 * i;
	return {
		factor: 2 ** exp,
		prefix,
		t100: 99.995 * 2 ** exp,
		t10: 9.9995 * 2 ** exp,
		t1: 0.99995 * 2 ** exp
	};
});

// Thresholds for 3 to 10 digits after the decimal point below the smallest factor.
const sigfigs = [-1, -2, -3, -4, -5, -6, -7, -8].map((exp) => parseFloat(`9.9995e${exp}`));

/**
 * True for units benchstat scales with binary prefixes: bytes in the
 * numerator, as in B/op, B/s and bytes/op.
 */
export function isBinaryUnit(unit: string): boolean {
	return /(^|[^A-Za-z])(B|MB|bytes)($|[^A-Za-z])/.test(unit.split('/')[0]);
}

/**
 * The benchstat scale for a set of values in one unit: at least three
 * significant digits for the non-zero value closest to zero.
 */
export function commonScale(values: number[], unit: string): Scaler {
	let min = 0;
	for (const v of values) {
		const a = Math.abs(v);
		if (a !== 0 && (min === 0 || a < min)) min = a;
	}
	if (min === 0) return { prec: 3, factor: 1, prefix: '' };
	const factors = isBinaryUnit(unit) ? iecFactors : siFactors;
	for (const f of factors) {
		if (min >= f.t100) return { prec: 1, factor: f.factor, prefix: f.prefix };
		if (min >= f.t10) return { prec: 2, factor: f.factor, prefix: f.prefix };
		if (min >= f.t1) return { prec: 3, factor: f.factor, prefix: f.prefix };
	}
	const last = factors[factors.length - 1];
	const v = min / last.factor;
	const i = sigfigs.findIndex((t, i) => v >= t || i === sigfigs.length - 1);
	return { prec: i + 3, factor: last.factor, prefix: last.prefix };
}

/** Formats a value with a scale from commonScale: "58.90µ", "1.250Mi". */
export function formatScaled(value: number, s: Scaler): string {
	return (value / s.factor).toFixed(s.prec) + s.prefix;
}

/**
 * A value as benchstat prints it in a column of the given unit, without the
 * unit: sec/op 0.0000589 gives "58.90µ", B/op 1310720 gives "1.250Mi".
 * allocs/op and other counts of whole things print plain: "171", "3.5".
 */
export function formatBenchstat(value: number, unit: string): string {
	if (unit === 'allocs/op') return formatPlain(value);
	return formatScaled(value, commonScale([value], unit));
}

/** Seconds per op with the unit, as in search results and the Benchmark page: "58.90µs". */
export function formatSeconds(sec: number): string {
	return formatBenchstat(sec, 'sec/op') + 's';
}

// --- go test ------------------------------------------------------------------

/**
 * ns/op in the Release table, from seconds: whole nanoseconds from 1000 up,
 * three significant digits below ("41213", "211", "14.2", "1.91").
 */
export function formatNsPerOp(sec: number): string {
	const ns = sec * 1e9;
	if (ns === 0 || Math.abs(ns) >= 999.5) return Math.round(ns).toString();
	return toSignificant(ns, 3);
}

/**
 * A float with four significant digits as go test prints it (testing's
 * prettyPrint): "31804", "688.3", "14.20", "1.910".
 */
export function formatGoTest(x: number): string {
	const y = Math.abs(x);
	if (y === 0 || y >= 999.95) return x.toFixed(0);
	if (y >= 99.995) return x.toFixed(1);
	if (y >= 9.9995) return x.toFixed(2);
	if (y >= 0.99995) return x.toFixed(3);
	if (y >= 0.099995) return x.toFixed(4);
	if (y >= 0.0099995) return x.toFixed(5);
	if (y >= 0.00099995) return x.toFixed(6);
	return x.toFixed(7);
}

/** MB/s in the Release table, from bytes per second: "31804", "688.3", "216.0". */
export function formatMBPerSec(bytesPerSec: number): string {
	return formatGoTest(bytesPerSec / 1e6);
}

/** A count or a median of counts: iterations, B/op, allocs/op, custom metrics. "24000", "3.5". */
export function formatPlain(n: number): string {
	if (Number.isInteger(n)) return n.toString();
	return formatGoTest(n);
}

// --- names -----------------------------------------------------------------------

/**
 * A package as lists, charts and headings name it: its path, or "(root)" for
 * the module's root package ".", whose last path element could also be the
 * name of a subpackage. URLs and API parameters keep ".".
 */
export function pkgLabel(pkg: string): string {
	return pkg === '.' ? '(root)' : pkg;
}

// --- changes and intervals -----------------------------------------------------

/**
 * A change in percent with its sign and one decimal: "+0.6%", "-1.8%", and
 * "0.0%" without a sign for a change that rounds to zero. minus replaces the
 * hyphen, for the headline figures that print "−1.8%".
 */
export function formatDelta(pct: number, minus = '-'): string {
	const abs = Math.abs(pct).toFixed(1);
	if (abs === '0.0') return '0.0%';
	return (pct < 0 ? minus : '+') + abs + '%';
}

/** Samples a run needs for a 95% interval of its median. */
const intervalSamples = 6;

/**
 * The interval of a median as the ± columns print it: "2%", as benchstat
 * does. The API sends null without an interval. A run of fewer than six
 * samples has none, so the text is empty and the title says why; with more
 * samples the interval reaches past zero, and the text is "?", as benchstat
 * prints it. samples is how many values the median comes from.
 */
export function formatInterval(
	ciPct: number | null,
	samples: number
): { text: string; title?: string } {
	if (ciPct !== null) return { text: ciPct.toFixed(0) + '%' };
	if (samples < intervalSamples) {
		return {
			text: '',
			title: `The interval needs at least ${intervalSamples} samples; this run has ${samples}`
		};
	}
	return { text: '?', title: 'The interval of the median reaches past zero' };
}

/** A share in percent with one decimal: "30.6%". */
export function formatPct(pct: number, digits = 1): string {
	return pct.toFixed(digits) + '%';
}

/** A time against the best of a suite, as the systems screens show it: "×1.83". */
export function formatRatio(ratio: number): string {
	return `×${ratio.toFixed(2)}`;
}

// --- profiles, bytes, durations --------------------------------------------------

// pprof's units: no minutes, so 190.64e9 ns is "190.64s".
const timeUnits: [string, number][] = [
	['hrs', 3600e9],
	['s', 1e9],
	['ms', 1e6],
	['µs', 1e3],
	['ns', 1]
];

const byteUnits: [string, number][] = [
	['TB', 2 ** 40],
	['GB', 2 ** 30],
	['MB', 2 ** 20],
	['kB', 2 ** 10],
	['B', 1]
];

/**
 * The unit pprof picks for a value of a profile in its sample unit
 * ("nanoseconds", "bytes" or "count"): the largest unit the value is at
 * least one of. Pass the result to formatProfileValue to print a table in
 * one unit, as pprof's top does.
 */
export function profileUnit(value: number, sampleUnit: string): string {
	const units =
		sampleUnit === 'nanoseconds' ? timeUnits : sampleUnit === 'bytes' ? byteUnits : null;
	if (!units) return '';
	const a = Math.abs(value);
	return (units.find(([, f]) => a >= f) ?? units[units.length - 1])[0];
}

/**
 * A profile value as pprof prints it: two decimals, ".00" dropped, in the
 * given unit or the value's own (profileUnit). Nanoseconds 12.41e9 give
 * "12.41s", 0.41e9 "410ms", and 0.82e9 in "s" gives "0.82s".
 */
export function formatProfileValue(value: number, sampleUnit: string, unit?: string): string {
	const u = unit ?? profileUnit(value, sampleUnit);
	const units = sampleUnit === 'nanoseconds' ? timeUnits : sampleUnit === 'bytes' ? byteUnits : [];
	const factor = units.find(([name]) => name === u)?.[1] ?? 1;
	const s = (value / factor).toFixed(2).replace(/\.00$/, '');
	if (s === '0' || s === '-0') return '0';
	return s + u;
}

const iecNames = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];

/** A size in bytes with binary prefixes: "512 B", "1.25 MiB", "182.34 GiB". */
export function formatBytes(bytes: number, digits = 2): string {
	let i = 0;
	let v = bytes;
	while (Math.abs(v) >= 1024 && i < iecNames.length - 1) {
		v /= 1024;
		i++;
	}
	return (i === 0 ? v.toFixed(0) : v.toFixed(digits)) + ' ' + iecNames[i];
}

/** A run's duration: "41m 12s", "2h 05m", "48s". */
export function formatDuration(seconds: number): string {
	const total = Math.round(seconds);
	const h = Math.floor(total / 3600);
	const m = Math.floor((total % 3600) / 60);
	const s = total % 60;
	if (h > 0) return `${h}h ${pad2(m)}m`;
	if (m > 0) return `${m}m ${s}s`;
	return `${s}s`;
}

// --- dates -------------------------------------------------------------------------
//
// Dates are printed in the offset the API wrote them with, so a release made
// at 18:47 in Berlin reads 18:47 for every reader, and the text does not
// depend on the browser's time zone.

const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

interface WallTime {
	year: number;
	month: number;
	day: number;
	hour: number;
	minute: number;
	/** "+0100", "+0000". */
	offset: string;
}

/** Reads an RFC 3339 date as written: "2026-12-05T18:47:02+01:00". */
function wallTime(rfc3339: string): WallTime {
	const m =
		/^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2}):(\d{2})(?::\d{2}(?:\.\d+)?)?)?\s*(Z|[+-]\d{2}:?\d{2})?$/i.exec(
			rfc3339.trim()
		);
	if (!m) throw new Error(`not an RFC 3339 date: ${rfc3339}`);
	const off = !m[6] || m[6].toUpperCase() === 'Z' ? '+0000' : m[6].replace(':', '');
	return {
		year: +m[1],
		month: +m[2],
		day: +m[3],
		hour: m[4] ? +m[4] : 0,
		minute: m[5] ? +m[5] : 0,
		offset: off
	};
}

function pad2(n: number): string {
	return n.toString().padStart(2, '0');
}

/** "Dec 5, 2026" */
export function formatDate(rfc3339: string): string {
	const t = wallTime(rfc3339);
	return `${months[t.month - 1]} ${t.day}, ${t.year}`;
}

/** "Dec 5", for pickers and short lists. */
export function formatDay(rfc3339: string): string {
	const t = wallTime(rfc3339);
	return `${months[t.month - 1]} ${t.day}`;
}

/** "Dec 5, 02:00", for nightly runs. */
export function formatDayTime(rfc3339: string): string {
	const t = wallTime(rfc3339);
	return `${months[t.month - 1]} ${t.day}, ${pad2(t.hour)}:${pad2(t.minute)}`;
}

/** "2026-12-05 18:47 +0100", for run metadata. */
export function formatTimestamp(rfc3339: string): string {
	const t = wallTime(rfc3339);
	return `${t.year}-${pad2(t.month)}-${pad2(t.day)} ${pad2(t.hour)}:${pad2(t.minute)} ${t.offset}`;
}

/** "Dec 5, 2026 6:47 PM", for log lines. */
export function formatDateTime(rfc3339: string): string {
	const t = wallTime(rfc3339);
	const h12 = t.hour % 12 === 0 ? 12 : t.hour % 12;
	const ampm = t.hour < 12 ? 'AM' : 'PM';
	return `${months[t.month - 1]} ${t.day}, ${t.year} ${h12}:${pad2(t.minute)} ${ampm}`;
}

// --- helpers -------------------------------------------------------------------------

/** n significant digits without exponent notation: 1.91, 14.2, 0.00512. */
function toSignificant(x: number, n: number): string {
	if (x === 0) return '0';
	const digits = n - 1 - Math.floor(Math.log10(Math.abs(x)));
	if (digits <= 0) return Math.round(x).toString();
	const s = x.toFixed(digits);
	// Rounding can add a digit (9.996 → "10.00"); print one decimal fewer.
	return s.replace('-', '').replace('.', '').replace(/^0+/, '').length > n
		? x.toFixed(digits - 1)
		: s;
}
