// Metrics, axes and value text of the Benchmark page's charts. Values come in
// the API's base units (seconds, bytes, bytes per second, counts).

import { commonScale, formatBytes, formatPlain, isBinaryUnit, type Scaler } from '#lib/format.ts';

/** How a unit of BenchmarkDetail.stats is labelled and scaled. */
export interface Metric {
	unit: string;
	/** Toggle and column label: go test's "MB/s" for B/s, the unit otherwise. */
	label: string;
	/** Text after a scaled number on an axis or in a tooltip: "s" in "58µs". */
	suffix: string;
	/**
	 * Throughput prints as the headline does, with a space and the unit on
	 * every axis label: "4.07 GB/s", "2 GB/s".
	 */
	spaced: boolean;
	/** True for B/s: a larger value is the better one. */
	higherIsBetter: boolean;
}

const plain: Scaler = { prec: 0, factor: 1, prefix: '' };

/** Toggle order: sec/op, throughput, memory, then custom units as the API lists them. */
const order = ['sec/op', 'B/s', 'B/op', 'allocs/op'];

export function metricOf(unit: string): Metric {
	switch (unit) {
		case 'sec/op':
			return { unit, label: 'sec/op', suffix: 's', spaced: false, higherIsBetter: false };
		case 'B/s':
			return { unit, label: 'MB/s', suffix: 'B/s', spaced: true, higherIsBetter: true };
		case 'B/op':
			return { unit, label: 'B/op', suffix: 'B', spaced: false, higherIsBetter: false };
		case 'allocs/op':
			return { unit, label: 'allocs/op', suffix: '', spaced: false, higherIsBetter: false };
		default:
			return {
				unit,
				label: unit,
				suffix: unit.startsWith('sec/') ? 's' : '',
				spaced: false,
				higherIsBetter: isRate(unit)
			};
	}
}

/** Units of time a rate may be per; the micro sign and the Greek mu both spell µs. */
const timeUnits = new Set(['s', 'sec', 'ms', 'us', '\u00b5s', '\u03bcs', 'ns', 'min', 'h']);

/**
 * True for a rate, where a larger value is the better one, as the server's
 * stats.HigherIsBetter: the part after the last "/" is a unit of time, alone
 * or after a hyphenated qualifier ("rows/ms", "Mrows/cpu-s"). Every other
 * unit is a cost.
 */
export function isRate(unit: string): boolean {
	const i = unit.lastIndexOf('/');
	if (i < 0) return false;
	const denom = unit.slice(i + 1);
	return timeUnits.has(denom.slice(denom.lastIndexOf('-') + 1));
}

/** The metrics of a benchmark in toggle order. */
export function metricsOf(units: string[]): Metric[] {
	const known = order.filter((u) => units.includes(u));
	return [...known, ...units.filter((u) => !order.includes(u))].map(metricOf);
}

/**
 * The scale of an axis or a group of values in a unit, chosen by the largest
 * value as benchstat chooses by the smallest: an axis from 0 to 160µ reads
 * 0µ, 40µ, ..., 160µ. Throughput uses decimal prefixes, as "22.25 GB/s" in
 * the headline; bytes per op use binary ones, as benchstat.
 */
export function scaleOf(values: number[], unit: string): Scaler {
	if (unit === 'allocs/op') return plain;
	const max = Math.max(0, ...values.map(Math.abs));
	if (max === 0) return plain;
	const binary = unit !== 'B/s' && isBinaryUnit(unit);
	return commonScale([max], binary ? 'B/op' : 'sec/op');
}

/**
 * Evenly spaced round values covering lo to hi, at most about count of them:
 * steps of 1, 2, 2.5 or 5 times a power of ten. A zero span gets one step
 * around its value.
 */
export function ticks(lo: number, hi: number, count = 5): number[] {
	if (!(hi > lo)) {
		const pad = lo === 0 ? 1 : Math.abs(lo) * 0.01;
		return ticks(lo - (lo === 0 ? 0 : pad), hi + pad, count);
	}
	const raw = (hi - lo) / Math.max(1, count - 1);
	const pow = 10 ** Math.floor(Math.log10(raw));
	const step = ([1, 2, 2.5, 5, 10].find((m) => m * pow >= raw * 0.999) ?? 10) * pow;
	const first = Math.floor(lo / step + 1e-9);
	const last = Math.ceil(hi / step - 1e-9);
	const out: number[] = [];
	for (let i = first; i <= last; i++) out.push(round(i * step, step));
	return out;
}

/** Ticks inside lo to hi only, for an axis whose ends are the data's. */
export function ticksWithin(lo: number, hi: number, count = 5): number[] {
	const eps = (hi - lo) * 1e-9;
	return ticks(lo, hi, count).filter((t) => t >= lo - eps && t <= hi + eps);
}

/** Removes the float noise of i * step: 0.30000000000000004 becomes 0.3. */
function round(v: number, step: number): number {
	const digits = Math.max(0, -Math.floor(Math.log10(step)) + 3);
	return Number(v.toFixed(Math.min(20, digits)));
}

/**
 * Labels of axis ticks in one scale with as few decimals as the step needs:
 * 0µ, 40µ, 80µ; 0.5m, 1.0m, 1.5m.
 */
export function tickLabels(values: number[], s: Scaler, suffix = '', sep = ''): string[] {
	const scaled = values.map((v) => v / s.factor);
	let decimals = 0;
	while (decimals < 6 && scaled.some((v) => Math.abs(v - Number(v.toFixed(decimals))) > 1e-6)) {
		decimals++;
	}
	return scaled.map((v) => (v === 0 ? '0' : v.toFixed(decimals)) + sep + s.prefix + suffix);
}

/** Labels of a chart's value axis: "40µ" as the mockup, "2 GB/s" for throughput. */
export function axisLabels(values: number[], m: Metric): string[] {
	const s = scaleOf(values, m.unit);
	return m.spaced ? tickLabels(values, s, m.suffix, ' ') : tickLabels(values, s);
}

/**
 * Which of count axis labels to draw when they sit step apart and the
 * widest is labelWidth: every k-th, counted back from the last, so that
 * none overlap.
 */
export function shownLabels(count: number, step: number, labelWidth: number): boolean[] {
	const every = step > 0 ? Math.max(1, Math.ceil((labelWidth + 8) / step)) : 1;
	return Array.from({ length: count }, (_, i) => (count - 1 - i) % every === 0);
}

/** A value with its unit, for tooltips: "288.5µs", "3.95 GB/s", "136B", "312". */
export function formatValue(v: number, m: Metric, s: Scaler = scaleOf([v], m.unit)): string {
	if (m.spaced) return (v / s.factor).toFixed(2) + ' ' + s.prefix + m.suffix;
	if (s === plain || s.factor === 1) return formatPlain(v) + m.suffix;
	return (v / s.factor).toFixed(s.prec) + s.prefix + m.suffix;
}

/** Throughput as the headline prints it, in decimal units: "22.25 GB/s", "688.33 MB/s". */
export function formatThroughput(bytesPerSec: number): string {
	const units: [string, number][] = [
		['TB/s', 1e12],
		['GB/s', 1e9],
		['MB/s', 1e6],
		['kB/s', 1e3]
	];
	const [name, f] = units.find(([, f]) => bytesPerSec >= f) ?? ['B/s', 1];
	return (bytesPerSec / f).toFixed(2) + ' ' + name;
}

/** b.SetBytes input as the Overview prints it: "1.09 MiB per op", "296 B per op". */
export function formatInput(bytes: number): string {
	return formatBytes(bytes) + ' per op';
}

/** The median of a sample, as benchstat's center. */
export function median(values: number[]): number {
	const s = [...values].sort((a, b) => a - b);
	const mid = s.length >> 1;
	return s.length % 2 === 1 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
}
