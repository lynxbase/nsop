import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, getCompare, getRun, getRuns } from './client';

function respond(body: unknown, status = 200) {
	return new Response(JSON.stringify(body), { status });
}

afterEach(() => {
	vi.unstubAllGlobals();
});

describe('api client', () => {
	it('shares a request in flight and aborts it only when every caller gave up', async () => {
		let fetchSignal: AbortSignal | undefined;
		const fetch = vi.fn((_url: string, init: RequestInit) => {
			fetchSignal = init.signal!;
			return new Promise<Response>(() => {});
		});
		vi.stubGlobal('fetch', fetch);

		const a = new AbortController();
		const b = new AbortController();
		const pa = getRun({ ref: 'shared' }, { signal: a.signal });
		const pb = getRun({ ref: 'shared' }, { signal: b.signal });
		expect(fetch).toHaveBeenCalledTimes(1);

		a.abort();
		await expect(pa).rejects.toThrow();
		expect(fetchSignal!.aborted).toBe(false);
		b.abort();
		await expect(pb).rejects.toThrow();
		expect(fetchSignal!.aborted).toBe(true);
	});

	it('starts a new fetch for a request made right after every caller gave up', async () => {
		const fetch = vi.fn(
			(_url: string, init: RequestInit) =>
				new Promise<Response>((resolve, reject) => {
					init.signal!.addEventListener('abort', () => reject(init.signal!.reason));
					setTimeout(() => resolve(respond({ runs: [] })), 0);
				})
		);
		vi.stubGlobal('fetch', fetch);

		const a = new AbortController();
		const pa = getRun({ ref: 'again' }, { signal: a.signal });
		a.abort();
		const pb = getRun({ ref: 'again' });
		await expect(pa).rejects.toThrow();
		await expect(pb).resolves.toEqual({ runs: [] });
		expect(fetch).toHaveBeenCalledTimes(2);
	});

	it('answers a repeated request from the cache', async () => {
		const fetch = vi.fn(async () => respond({ runs: [] }));
		vi.stubGlobal('fetch', fetch);
		await getRuns();
		await getRuns();
		expect(fetch).toHaveBeenCalledTimes(1);
		await getRuns({}, { fresh: true });
		expect(fetch).toHaveBeenCalledTimes(2);
	});

	it('carries the status and the server message', async () => {
		vi.stubGlobal('fetch', async () => respond({ error: 'run nope not found' }, 404));
		const err = await getRun({ ref: 'nope' }).catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.status).toBe(404);
		expect(err.message).toBe('run nope not found');
	});

	it('lists a benchmark the answer holds twice once, the later entry', async () => {
		const row = (name: string, secPerOp: number) => ({ name, procs: 32, secPerOp });
		vi.stubGlobal(
			'fetch',
			vi.fn(async (url: string) =>
				respond(
					url.startsWith('/api/v1/compare')
						? {
								packages: [{ pkg: 'pkg/a', rows: [row('B/a/b', 1), row('B/a/b', 2)] }],
								onlyBase: ['pkg/a B/c', 'pkg/a B/c'],
								onlyHead: []
							}
						: {
								packages: [
									{ pkg: 'pkg/a', benchmarks: [row('B/a', 1), row('B/a/b', 2), row('B/a/b', 3)] }
								]
							}
				)
			)
		);
		const run = await getRun({ ref: 'twice' });
		expect(run.packages[0].benchmarks).toEqual([row('B/a', 1), row('B/a/b', 3)]);
		const cmp = await getCompare({ base: 'a', head: 'twice' });
		expect(cmp.packages[0].rows).toEqual([row('B/a/b', 2)]);
		expect(cmp.onlyBase).toEqual(['pkg/a B/c']);
	});
});
