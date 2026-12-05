import { describe, expect, it } from 'vitest';
import {
	axisLabels,
	formatThroughput,
	formatValue,
	isRate,
	metricOf,
	metricsOf,
	scaleOf,
	shownLabels,
	tickLabels,
	ticks,
	ticksWithin
} from './scale';

describe('axis ticks', () => {
	it('covers zero to the largest value in round steps', () => {
		expect(ticks(0, 0.000155)).toEqual([0, 0.00005, 0.0001, 0.00015, 0.0002]);
		expect(ticks(0, 0.000148)).toEqual([0, 0.00005, 0.0001, 0.00015]);
		expect(ticks(0, 7)).toEqual([0, 2, 4, 6, 8]);
		expect(ticks(0, 0)).toEqual([0, 0.25, 0.5, 0.75, 1]);
	});

	it('keeps ticks within the data range of a samples axis', () => {
		expect(ticksWithin(0.000268, 0.0003)).toEqual([0.00027, 0.00028, 0.00029, 0.0003]);
	});

	it('labels ticks in one benchstat scale with the decimals the step needs', () => {
		const t = ticks(0, 0.000148);
		expect(tickLabels(t, scaleOf(t, 'sec/op'))).toEqual(['0µ', '50µ', '100µ', '150µ']);
		const ms = [0, 0.0005, 0.001, 0.0015];
		expect(tickLabels(ms, scaleOf(ms, 'sec/op'), 's')).toEqual(['0ms', '0.5ms', '1.0ms', '1.5ms']);
	});

	it('uses decimal prefixes for throughput and binary ones for bytes per op', () => {
		expect(axisLabels([0, 2e9, 4e9], metricOf('B/s'))).toEqual(['0 GB/s', '2 GB/s', '4 GB/s']);
		expect(tickLabels([0, 2048, 4096], scaleOf([4096], 'B/op'))).toEqual(['0Ki', '2Ki', '4Ki']);
		expect(tickLabels([0, 1, 2], scaleOf([2], 'allocs/op'))).toEqual(['0', '1', '2']);
	});

	it('drops every other label when they would overlap', () => {
		expect(shownLabels(5, 100, 60)).toEqual([true, true, true, true, true]);
		expect(shownLabels(5, 50, 60)).toEqual([true, false, true, false, true]);
		expect(shownLabels(4, 50, 60)).toEqual([false, true, false, true]);
	});
});

describe('metric values', () => {
	it('orders the toggles as the mockup and keeps custom units last', () => {
		const units = ['sec/op', 'B/op', 'allocs/op', 'B/s', 'values'];
		expect(metricsOf(units).map((m) => m.label)).toEqual([
			'sec/op',
			'MB/s',
			'B/op',
			'allocs/op',
			'values'
		]);
	});

	it('prints a value with its unit', () => {
		expect(formatValue(0.000288477, metricOf('sec/op'))).toBe('288.5µs');
		expect(formatValue(3949800000, metricOf('B/s'))).toBe('3.95 GB/s');
		expect(formatValue(136, metricOf('B/op'))).toBe('136B');
		expect(formatValue(4.7636e-9, metricOf('sec/token'))).toBe('4.764ns');
		expect(formatValue(312, metricOf('values'))).toBe('312');
		expect(formatThroughput(22251800000)).toBe('22.25 GB/s');
	});
});

describe('metric direction', () => {
	it('treats units per unit of time as rates, as the server does', () => {
		for (const u of [
			'B/s',
			'rows/s',
			'flush-rows/s',
			'Mrows/cpu-s',
			'rows/ms',
			'ops/wall-min',
			'x/µs'
		]) {
			expect(isRate(u), u).toBe(true);
		}
		for (const u of [
			'sec/op',
			'B/op',
			'allocs/op',
			'values',
			'sec/token',
			'B-heap-peak',
			'rows/op'
		]) {
			expect(isRate(u), u).toBe(false);
		}
		expect(metricOf('Mrows/cpu-s').higherIsBetter).toBe(true);
	});
});
