<!--
	The functions of a profile as pprof's top prints them: flat, flat%, sum%,
	cum, cum%, sorted by flat or cum, each name a button that selects the
	function and each source a link to its line. In a diff: base flat, head
	flat and their change, sorted by the size of the change.
-->
<script lang="ts">
	import type { ProfileFunction } from '#lib/api/types.ts';
	import { formatDelta, formatPct, formatProfileValue } from '#lib/format.ts';
	import { changeLevel, tableUnit } from './flame.ts';

	interface Props {
		functions: ProfileFunction[];
		/** Sample unit: "nanoseconds", "bytes" or "count". */
		unit: string;
		total: number;
		/** Rows shown before "Show all". */
		limit: number;
		/** Show only the functions marked 1; null shows all. */
		filter?: Uint8Array | null;
		/** Full name of the selected function. */
		selected?: string;
		/** Base columns instead of cum; diff.sampleNs as in changeLevel. */
		diff?: { sampleNs: number | null } | null;
		onselect: (f: ProfileFunction) => void;
	}

	let {
		functions,
		unit,
		total,
		limit,
		filter = null,
		selected = '',
		diff = null,
		onselect
	}: Props = $props();

	let sortBy = $state<'flat' | 'cum'>('flat');
	let all = $state(false);

	const valueUnit = $derived(tableUnit(total, unit));
	const fmt = (v: number) => formatProfileValue(v, unit, valueUnit);
	const pct = (v: number) => (total > 0 ? formatPct((v / total) * 100) : '0%');

	const rows = $derived.by(() => {
		const out: ProfileFunction[] = [];
		functions.forEach((f, i) => {
			if (filter && !filter[i]) return;
			if (diff ? f.flat > 0 || (f.baseFlat ?? 0) > 0 : f.flat > 0 || f.cum > 0) out.push(f);
		});
		if (diff) {
			const d = (f: ProfileFunction) => Math.abs(f.flat - (f.baseFlat ?? 0));
			return out.sort((a, b) => d(b) - d(a) || b.flat - a.flat);
		}
		const key = sortBy;
		return out.sort((a, b) => b[key] - a[key] || b.flat - a.flat || b.cum - a.cum);
	});

	const shown = $derived(all ? rows : rows.slice(0, limit));
	const sums = $derived.by(() => {
		let s = 0;
		return shown.map((f) => (s += f.flat));
	});

	/** The Go version a standard library link points at: "go1.27.4". */
	function goVersion(url: string | null): string | null {
		return url ? (/\/blob\/(go[0-9][^/]*)\//.exec(url)?.[1] ?? null) : null;
	}

	function change(f: ProfileFunction) {
		const base = f.baseFlat ?? 0;
		const level = changeLevel(f.flat, base, { sampleNs: diff?.sampleNs ?? null, total });
		const d = f.flat - base;
		const sign = d > 0 ? '+' : d < 0 ? '-' : '';
		return {
			delta: sign + fmt(Math.abs(d)),
			pct: base === 0 ? 'new' : level === 0 ? '~' : formatDelta((f.flat / base - 1) * 100),
			cls: level > 0 ? 'bad' : level < 0 ? 'good' : 'muted'
		};
	}
</script>

<div class="box">
	<table class="t">
		<thead>
			<tr>
				{#if diff}
					<th>base flat</th>
					<th>head flat</th>
					<th>delta</th>
					<th>delta%</th>
				{:else}
					<th aria-sort={sortBy === 'flat' ? 'descending' : undefined}>
						<button type="button" class:on={sortBy === 'flat'} onclick={() => (sortBy = 'flat')}>
							flat
						</button>
					</th>
					<th>flat%</th>
					<th>sum%</th>
					<th aria-sort={sortBy === 'cum' ? 'descending' : undefined}>
						<button type="button" class:on={sortBy === 'cum'} onclick={() => (sortBy = 'cum')}>
							cum
						</button>
					</th>
					<th>cum%</th>
				{/if}
				<th class="l fncol">Function</th>
				<th class="l">Source</th>
			</tr>
		</thead>
		<tbody>
			{#each shown as f, i (f.name)}
				{@const go = f.origin === 'std' ? goVersion(f.link?.url ?? null) : null}
				<tr class:picked={f.name === selected}>
					{#if diff}
						{@const c = change(f)}
						<td>{fmt(f.baseFlat ?? 0)}</td>
						<td>{fmt(f.flat)}</td>
						<td class={c.cls}>{c.delta}</td>
						<td class={c.cls}>{c.pct}</td>
					{:else}
						<td>{fmt(f.flat)}</td>
						<td>{pct(f.flat)}</td>
						<td>{pct(sums[i])}</td>
						<td>{fmt(f.cum)}</td>
						<td>{pct(f.cum)}</td>
					{/if}
					<td class="l fncell">
						<button type="button" class="fn" title={f.name} onclick={() => onselect(f)}>
							{f.short}
						</button>
					</td>
					<td class="l src">
						{#if go && f.link?.url}
							<a class="go" href={f.link.url} title="{f.link.path}:{f.link.line}">{go}</a>
						{:else if f.link?.url}
							<a href={f.link.url} title={f.link.path}>{f.link.file}:{f.link.line}</a>
						{:else if f.link}
							<span class="muted" title={f.link.path}>{f.link.file}:{f.link.line}</span>
						{/if}
					</td>
				</tr>
			{:else}
				<tr><td class="l empty" colspan="7">No function matches the search.</td></tr>
			{/each}
		</tbody>
	</table>
</div>
{#if rows.length > limit}
	<div class="more">
		<button type="button" class="btn" onclick={() => (all = !all)}>
			{all ? `Show the top ${limit}` : `Show all ${rows.length}`}
		</button>
	</div>
{/if}

<style>
	.box {
		overflow-x: auto;
		border: 1px solid #dadce0;
		border-radius: 4px;
	}
	th button {
		font: inherit;
		color: inherit;
		background: none;
		border: 0;
		padding: 0;
		cursor: pointer;
	}
	th button:hover {
		text-decoration: underline;
	}
	th button.on {
		color: #202124;
	}
	/*
	 * The function column takes the width the table has to spare and cuts
	 * long names, which the title shows in full; the other columns keep
	 * their content width.
	 */
	.fncol {
		width: 100%;
	}
	.fncell {
		max-width: 0;
		min-width: 160px;
	}
	.fn {
		display: block;
		max-width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
		font: inherit;
		color: inherit;
		background: none;
		border: 0;
		padding: 0;
		cursor: pointer;
		text-align: left;
	}
	.fn:hover {
		color: #1967d2;
		text-decoration: underline;
	}
	tr.picked td {
		background: #e8f0fe;
	}
	.src {
		font-family: Geist, Arial, sans-serif;
	}
	a.go {
		color: #5f6368;
	}
	.empty {
		color: #5f6368;
		font-family: Geist, Arial, sans-serif;
	}
	.more {
		padding: 6px 0 0 2px;
		margin-left: -6px;
	}
</style>
