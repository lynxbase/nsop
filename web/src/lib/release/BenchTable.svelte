<!--
	The benchmark table of the Release screen, grouped by package. Numeric
	headers sort the rows inside each package; group rows collapse.
-->
<script lang="ts">
	import type { RunRef } from '#lib/api/types.ts';
	import {
		formatDelta,
		formatInterval,
		formatMBPerSec,
		formatNsPerOp,
		formatPlain,
		pkgLabel
	} from '#lib/format.ts';
	import { benchmarkUrl, type RunLink } from '#lib/url.ts';
	import DeltaChip from '#lib/ui/DeltaChip.svelte';
	import GroupRow from '#lib/ui/GroupRow.svelte';
	import Sparkline from '#lib/ui/Sparkline.svelte';
	import {
		customLabel,
		customShown,
		customText,
		filesText,
		nameParts,
		recentHistory,
		type ColumnKey,
		type ShownPackage,
		type Sort,
		type SortKey
	} from './table.ts';

	interface Props {
		/** The run, for links. */
		run: RunLink;
		/** Samples per benchmark: the run's go test -count. */
		samples: number;
		packages: ShownPackage[];
		historyRuns: RunRef[];
		/** Label of the previous run for the change column; null without one. */
		previousLabel: string | null;
		/** Columns to show besides Benchmark and ns/op. */
		visible: Set<ColumnKey>;
		closed: Set<string>;
		sort: Sort | null;
		onsort: (key: SortKey) => void;
		ontoggle: (pkg: string) => void;
		/** The page filtered to one package. */
		pkgHref: (pkg: string) => string;
	}

	let {
		run,
		samples,
		packages,
		historyRuns,
		previousLabel,
		visible,
		closed,
		sort,
		onsort,
		ontoggle,
		pkgHref
	}: Props = $props();

	const colspan = $derived(2 + visible.size);

	function tone(d: { pct: number | null; significant: boolean } | null) {
		if (!d?.significant || d.pct === null) return 'neutral';
		return d.pct < 0 ? 'good' : 'bad';
	}
</script>

{#snippet sortable(key: SortKey, label: string)}
	{@const on = sort?.key === key}
	<th aria-sort={on ? (sort!.desc ? 'descending' : 'ascending') : undefined}>
		<button type="button" class="sort" onclick={() => onsort(key)}>
			{label}{#if on}<span class="arrow" aria-hidden="true">{sort!.desc ? '↓' : '↑'}</span>{/if}
		</button>
	</th>
{/snippet}

<div class="tbox">
	<table class="t">
		<thead>
			<tr>
				<th class="l" style="width: 30%">Benchmark</th>
				{#if visible.has('n')}{@render sortable('n', 'N')}{/if}
				{@render sortable('ns', 'ns/op')}
				{#if visible.has('ci')}{@render sortable('ci', '±')}{/if}
				{#if visible.has('mbs')}{@render sortable('mbs', 'MB/s')}{/if}
				{#if visible.has('bop')}{@render sortable('bop', 'B/op')}{/if}
				{#if visible.has('allocs')}{@render sortable('allocs', 'allocs/op')}{/if}
				{#if visible.has('custom')}<th class="l">Custom metrics</th>{/if}
				{#if visible.has('delta')}
					{@render sortable('delta', previousLabel ? `vs ${previousLabel}` : 'vs previous')}
				{/if}
				{#if visible.has('history')}<th>Last 6 releases</th>{/if}
				{#if visible.has('links')}<th class="l">Links</th>{/if}
			</tr>
		</thead>
		<tbody>
			{#each packages as { group, rows } (group.pkg)}
				{@const open = !closed.has(group.pkg)}
				{@const files = filesText(group.files)}
				{@const label = pkgLabel(group.pkg)}
				<GroupRow {colspan} {open} name={label} rowToggle ontoggle={() => ontoggle(group.pkg)}>
					<a class="m pkg" href={pkgHref(group.pkg)} title="Show only {label}">{label}</a>
					<span class="muted">
						· {rows.length === group.benchmarks.length
							? group.benchmarks.length
							: `${rows.length} of ${group.benchmarks.length}`}
						benchmarks{#if files}{' '}· {files}{/if}{#if group.geomeanPct !== null}
							{' '}· geomean {formatDelta(group.geomeanPct)}{/if}
						· {group.faster} faster · {group.slower} slower
					</span>
				</GroupRow>
				{#if open}
					{#each rows as b (b.name)}
						{@const name = nameParts(b)}
						<tr>
							<td class="l wrap">
								<a href={benchmarkUrl(run, group.pkg, b.name)}>
									{name.parent}<span class="rest">
										{#each name.rest.split(/(?=\/)/) as s, i (i)}<wbr />{s}{/each}
									</span>
								</a>
							</td>
							{#if visible.has('n')}<td class="muted">{b.n}</td>{/if}
							<td>{formatNsPerOp(b.secPerOp)}</td>
							{#if visible.has('ci')}
								{@const ci = formatInterval(b.ciPct, samples)}
								<td class="muted" title={ci.title}>{ci.text}</td>
							{/if}
							{#if visible.has('mbs')}
								<td>{b.bytesPerSec === null ? '' : formatMBPerSec(b.bytesPerSec)}</td>
							{/if}
							{#if visible.has('bop')}
								<td>{b.bytesPerOp === null ? '' : formatPlain(b.bytesPerOp)}</td>
							{/if}
							{#if visible.has('allocs')}
								<td>{b.allocsPerOp === null ? '' : formatPlain(b.allocsPerOp)}</td>
							{/if}
							{#if visible.has('custom')}
								{@const more = b.custom.slice(customShown)}
								{@const shown = b.custom.slice(0, customShown)}
								<!-- "+N" shares the last metric's unbreakable span, so it never wraps alone. -->
								<td class="l wrap">
									{#each shown as c, i (c.unit)}
										{@const t = customText(c)}
										{@const last = i === shown.length - 1}
										{#if i > 0}{' '}{/if}<span class="metric">
											{t.value}
											<span class="muted">
												{t.unit}{last ? '' : ' ·'}
											</span>{#if last && more.length > 0}{' '}<span
													class="muted"
													title={b.custom.map(customLabel).join('\n')}
												>
													<span aria-hidden="true">+{more.length}</span><span class="sr">
														and {more.map(customLabel).join(', ')}
													</span>
												</span>{/if}
										</span>
									{/each}
								</td>
							{/if}
							{#if visible.has('delta')}
								<td><DeltaChip delta={b.delta} empty={previousLabel ? 'new' : 'n/a'} /></td>
							{/if}
							{#if visible.has('history')}
								{@const h = recentHistory(b, historyRuns)}
								<td>
									<span title={h.title}><Sparkline values={h.values} tone={tone(b.delta)} /></span>
								</td>
							{/if}
							{#if visible.has('links')}
								{@const links = [
									{ label: 'src', href: b.src?.url ?? null },
									{ label: 'test', href: b.test?.url ?? null },
									{
										label: 'profile',
										href:
											b.profiles.length > 0
												? benchmarkUrl(run, group.pkg, b.name, { tab: 'profile' })
												: null
									}
								].filter((l) => l.href !== null)}
								<td class="l sans">
									{#each links as l, i (l.label)}{i > 0 ? ' · ' : ''}<a href={l.href}>
											{l.label}
										</a>{/each}
								</td>
							{/if}
						</tr>
					{/each}
				{/if}
			{/each}
		</tbody>
	</table>
</div>

<style>
	.pkg {
		font-weight: 500;
	}
	.rest {
		color: #5f6368;
	}
	.sans {
		font-family: Geist, Arial, sans-serif;
	}
	.sort {
		font: inherit;
		color: inherit;
		background: none;
		border: 0;
		padding: 0;
		cursor: pointer;
		white-space: nowrap;
	}
	.sort:hover {
		color: #202124;
	}
	.arrow {
		margin-left: 3px;
	}
	/* Long names break at their slashes and custom metrics between metrics,
	   so the table fits 1440 px on runs with long names and many metrics.
	   Narrower screens scroll the table in its box instead. */
	@media (min-width: 1200px) {
		.t td.wrap {
			white-space: normal;
		}
	}
	/* Chrome breaks at <wbr> even in nowrap text, so the breaks go too. */
	@media (max-width: 1199.98px) {
		wbr {
			display: none;
		}
	}
	.metric {
		white-space: nowrap;
	}
	/* Keeps .sr inside the scrolling table box, out of the page's width. */
	.metric:has(.sr) {
		position: relative;
	}
	.sr {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
