import { describe, expect, it } from 'vitest';
import {
	commonScale,
	formatBenchstat,
	formatBytes,
	formatDate,
	formatDateTime,
	formatDayTime,
	formatDelta,
	formatDuration,
	formatInterval,
	formatMBPerSec,
	formatNsPerOp,
	formatProfileValue,
	formatScaled,
	formatTimestamp,
	profileUnit
} from './format';

describe('formatInterval', () => {
	it('prints the interval in whole percent', () => {
		expect(formatInterval(1.6, 10)).toEqual({ text: '2%' });
		expect(formatInterval(0, 5)).toEqual({ text: '0%' });
	});
	it('leaves a run of fewer than six samples empty and says why', () => {
		expect(formatInterval(null, 5)).toEqual({
			text: '',
			title: 'The interval needs at least 6 samples; this run has 5'
		});
	});
	it('prints ? for an interval that reaches past zero', () => {
		expect(formatInterval(null, 6)).toEqual({
			text: '?',
			title: 'The interval of the median reaches past zero'
		});
	});
});

describe('benchstat values', () => {
	it('scales sec/op with SI prefixes and four digits', () => {
		expect(formatBenchstat(0.0000589, 'sec/op')).toBe('58.90µ');
		expect(formatBenchstat(0.0145, 'sec/op')).toBe('14.50m');
		expect(formatBenchstat(0.000001226, 'sec/op')).toBe('1.226µ');
		expect(formatBenchstat(0.0002043, 'sec/op')).toBe('204.3µ');
		expect(formatBenchstat(0, 'sec/op')).toBe('0.000');
	});

	it('switches prefix where benchunit does', () => {
		expect(formatBenchstat(0.99995, 'sec/op')).toBe('1.000');
		expect(formatBenchstat(0.9999, 'sec/op')).toBe('999.9m');
		expect(formatBenchstat(0.00000000099995, 'sec/op')).toBe('1.000n');
		expect(formatBenchstat(0.000000000099, 'sec/op')).toBe('0.09900n');
	});

	it('scales bytes with binary prefixes', () => {
		expect(formatBenchstat(1310720, 'B/op')).toBe('1.250Mi');
		expect(formatBenchstat(0.99995 * 1024, 'B/s')).toBe('1.000Ki');
		expect(formatBenchstat(1023.9, 'B/s')).toBe('1023.9');
		expect(formatBenchstat(0.5, 'B/op')).toBe('0.5000');
		expect(formatBenchstat(171, 'allocs/op')).toBe('171');
	});

	it('uses the value closest to zero for a common scale', () => {
		const s = commonScale([0.00002109, 0.000001812], 'sec/op');
		expect(formatScaled(0.00002109, s)).toBe('21.090µ');
		expect(formatScaled(0.000001812, s)).toBe('1.812µ');
	});
});

describe('go test values', () => {
	it('prints ns/op as the Release table shows it', () => {
		expect(formatNsPerOp(41213e-9)).toBe('41213');
		expect(formatNsPerOp(1.91e-9)).toBe('1.91');
		expect(formatNsPerOp(14.2e-9)).toBe('14.2');
		expect(formatNsPerOp(11e-9)).toBe('11.0');
		expect(formatNsPerOp(211e-9)).toBe('211');
		expect(formatNsPerOp(999.7e-9)).toBe('1000');
	});

	it('prints MB/s with four significant digits', () => {
		expect(formatMBPerSec(31803.56e6)).toBe('31804');
		expect(formatMBPerSec(688.33e6)).toBe('688.3');
		expect(formatMBPerSec(216e6)).toBe('216.0');
	});
});

describe('changes, profiles, sizes', () => {
	it('prints deltas with a sign and one decimal', () => {
		expect(formatDelta(-1.84)).toBe('-1.8%');
		expect(formatDelta(0.6)).toBe('+0.6%');
		expect(formatDelta(0)).toBe('0.0%');
		expect(formatDelta(-0.04, '−')).toBe('0.0%');
		expect(formatDelta(0.049)).toBe('0.0%');
		expect(formatDelta(-1.8, '−')).toBe('−1.8%');
	});

	it('prints profile values as pprof does', () => {
		expect(formatProfileValue(12.41e9, 'nanoseconds')).toBe('12.41s');
		expect(formatProfileValue(0.41e9, 'nanoseconds')).toBe('410ms');
		expect(formatProfileValue(0.82e9, 'nanoseconds', 's')).toBe('0.82s');
		expect(profileUnit(12.8e9, 'nanoseconds')).toBe('s');
		expect(formatProfileValue(190.64e9, 'nanoseconds')).toBe('190.64s');
		expect(formatProfileValue(0, 'nanoseconds', 's')).toBe('0');
	});

	it('prints sizes and durations', () => {
		expect(formatBytes(1310720)).toBe('1.25 MiB');
		expect(formatBytes(512)).toBe('512 B');
		expect(formatDuration(41 * 60 + 12)).toBe('41m 12s');
		expect(formatDuration(3600 + 5 * 60 + 2)).toBe('1h 05m');
	});
});

describe('dates', () => {
	const d = '2026-12-05T18:47:02+01:00';
	it('prints the wall time of the given offset', () => {
		expect(formatDate(d)).toBe('Dec 5, 2026');
		expect(formatDayTime('2026-12-05T02:00:00Z')).toBe('Dec 5, 02:00');
		expect(formatTimestamp(d)).toBe('2026-12-05 18:47 +0100');
		expect(formatDateTime(d)).toBe('Dec 5, 2026 6:47 PM');
		expect(formatDateTime('2026-12-05T00:05:00Z')).toBe('Dec 5, 2026 12:05 AM');
	});
});
