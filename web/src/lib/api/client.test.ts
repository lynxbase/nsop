import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, getRun, getRuns } from './client';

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
});
