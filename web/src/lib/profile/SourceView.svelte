<!--
	One function's source with flat and cum per line, lines with samples
	tinted by their share, in a box that opens centred on the hottest line.
	Each line number links to the line on GitHub.
-->
<script lang="ts">
	import { tick } from 'svelte';
	import { ApiError, getProfileSource, type RunAt } from '#lib/api/client.ts';
	import type { ProfileFunction, ProfileSourceResponse, ProfileType } from '#lib/api/types.ts';
	import { formatProfileValue } from '#lib/format.ts';
	import { tableUnit } from './flame.ts';

	interface Props {
		/** The run, pkg and name of the benchmark, and the profile's sample type. */
		run: RunAt;
		pkg: string;
		name: string;
		type: ProfileType;
		fn: ProfileFunction;
		unit: string;
		/** The profile total, which sets the unit as in the top table. */
		total: number;
		/** Box height in pixels. */
		height?: number;
	}

	let { run, pkg, name, type, fn, unit, total, height = 520 }: Props = $props();

	type State =
		| { state: 'ok'; data: ProfileSourceResponse }
		| { state: 'missing' }
		| { state: 'error'; message: string };

	/** The last answer; the box keeps it, dimmed, while the next function loads. */
	let load = $state.raw<State | null>(null);
	let pending = $state(true);
	let box: HTMLDivElement | undefined = $state();

	$effect(() => {
		const ac = new AbortController();
		const q = { pkg, name, type, func: fn.name };
		pending = true;
		getProfileSource(run, q, { signal: ac.signal }).then(
			async (data) => {
				load = { state: 'ok', data };
				pending = false;
				await tick();
				centreHottest();
			},
			(e) => {
				if (ac.signal.aborted) return;
				pending = false;
				load =
					e instanceof ApiError && e.status === 404
						? { state: 'missing' }
						: { state: 'error', message: e instanceof Error ? e.message : String(e) };
			}
		);
		return () => ac.abort();
	});

	const valueUnit = $derived(tableUnit(total, unit));
	const fmt = (v: number) => (v === 0 ? '.' : formatProfileValue(v, unit, valueUnit));

	const hottest = $derived.by(() => {
		if (load?.state !== 'ok') return null;
		let best: { n: number; cum: number; flat: number } | null = null;
		for (const l of load.data.lines) {
			if (l.cum > 0 && (!best || l.cum > best.cum || (l.cum === best.cum && l.flat > best.flat))) {
				best = l;
			}
		}
		return best;
	});

	/** Name of the function without its package: "(*phrase).appendMatches". */
	const bare = $derived.by(() => {
		const last = fn.pkg.split('/').pop() + '.';
		return fn.short.startsWith(last) ? fn.short.slice(last.length) : fn.short;
	});

	const headLink = $derived(
		!pending && load?.state === 'ok' ? (load.data.function.link ?? load.data.link) : fn.link
	);

	function lineUrl(url: string | null, n: number): string | null {
		return url ? url.replace(/#.*$/, '') + '#L' + n : null;
	}

	function tint(cum: number): string {
		if (cum === 0 || !hottest) return '';
		// The mockup's #fef7e0 is this yellow at 0.12; the hottest line gets 0.2.
		return `background: rgb(251 188 4 / ${(0.06 + 0.14 * (cum / hottest.cum)).toFixed(3)})`;
	}

	/**
	 * Scrolls the hottest line to the middle of the box, by whole lines, so
	 * that the top line starts right below the sticky header and none is cut
	 * by it, the end of the box included.
	 */
	function centreHottest() {
		if (!box || !hottest) return;
		const row = box.querySelector<HTMLElement>(`[data-n="${hottest.n}"]`);
		const first = box.querySelector<HTMLElement>('tbody tr');
		const head = box.querySelector<HTMLElement>('thead');
		if (!row || !first || !head) return;
		const headH = head.getBoundingClientRect().height;
		const rowH = row.getBoundingClientRect().height;
		// Offsets in the scrolled content; first.top - headH is where line i = 0 meets the header.
		const at = (el: HTMLElement) =>
			el.getBoundingClientRect().top -
			box!.getBoundingClientRect().top -
			box!.clientTop +
			box!.scrollTop;
		const origin = at(first) - headH;
		const centred = at(row) - headH - (box.clientHeight - headH - rowH) / 2;
		const last = Math.floor((box.scrollHeight - box.clientHeight - origin) / rowH);
		const i = Math.max(0, Math.min(Math.round((centred - origin) / rowH), last));
		box.scrollTop = origin + i * rowH;
	}
</script>

<div class="head">
	<span>Source, hot lines shaded</span>
	{#if headLink?.url}
		<a href={headLink.url}>{headLink.file}:{headLink.line} on GitHub</a>
	{/if}
</div>
{#if load?.state === 'missing' && !pending}
	<div class="note">
		No source is stored for <span class="m">{fn.short}</span>.
		{#if fn.link?.url}<a href={fn.link.url}>{fn.link.file}:{fn.link.line} on GitHub</a>{/if}
	</div>
{:else if load?.state === 'error' && !pending}
	<div class="note bad" role="alert">Could not load the source: {load.message}</div>
{:else}
	<div
		class="box"
		class:loading={pending}
		bind:this={box}
		style:max-height="{height}px"
		style:min-height={load?.state !== 'ok' ? `${Math.min(height, 240)}px` : undefined}
		aria-busy={pending}
	>
		{#if load?.state === 'ok'}
			{@const link = load.data.link}
			<table class="t">
				<thead>
					<tr>
						<th>flat</th>
						<th>cum</th>
						<th>line</th>
						<th class="l">{link.file} · {bare}</th>
					</tr>
				</thead>
				<tbody>
					{#each load.data.lines as l, i (i)}
						{@const href = lineUrl(link.url, l.n)}
						<tr data-n={l.n} style={tint(l.cum)}>
							<td class="muted">{fmt(l.flat)}</td>
							<td class="muted">{fmt(l.cum)}</td>
							<td class="muted">
								{#if href}<a class="ln" {href}>{l.n}</a>{:else}{l.n}{/if}
							</td>
							<td class="l code">{l.text}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</div>
{/if}

<style>
	.head {
		font-size: 12px;
		color: #5f6368;
		margin-bottom: 6px;
		display: flex;
		gap: 12px;
	}
	.head a {
		margin-left: auto;
	}
	.box {
		overflow: auto;
		border: 1px solid #dadce0;
		border-radius: 4px;
	}
	.box.loading {
		background: #f8f9fa;
	}
	.box.loading table {
		opacity: 0.5;
	}
	.box :global(.t) {
		font-size: 12px;
	}
	.box th {
		position: sticky;
		top: 0;
		z-index: 1;
	}
	.code {
		white-space: pre;
		tab-size: 4;
	}
	a.ln {
		color: #5f6368;
	}
	a.ln:hover {
		color: #1967d2;
	}
	.note {
		font-size: 12px;
		color: #5f6368;
		padding: 8px 0;
	}
	.note.bad {
		color: #b3261e;
	}
</style>
