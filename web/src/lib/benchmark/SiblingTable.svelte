<!--
	The sub-benchmarks of one parent as go test prints them, with the change
	against the previous run and a sparkline of the history runs. The current
	row is tinted; every row opens its sub-benchmark.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import type { BenchmarkDetail, SiblingRow } from '#lib/api/types.ts';
	import {
		formatInterval,
		formatMBPerSec,
		formatNsPerOp,
		formatGoTest,
		formatPlain
	} from '#lib/format.ts';
	import DeltaChip from '#lib/ui/DeltaChip.svelte';
	import Sparkline from '#lib/ui/Sparkline.svelte';

	interface Props {
		detail: BenchmarkDetail;
		/** The page of a sub-benchmark by its full name. */
		href: (name: string) => string;
	}

	let { detail, href }: Props = $props();

	const rows = $derived(detail.siblings);
	const hasThroughput = $derived(rows.some((r) => r.bytesPerSec !== null));
	const customUnits = $derived([...new Set(rows.flatMap((r) => r.custom.map((c) => c.unit)))]);
	const historyLabel = $derived.by(() => {
		const n = detail.historyRuns.length;
		const what = detail.historyRuns.every((r) => r.kind === 'release') ? 'release' : 'run';
		return n === 1 ? `Last ${what}` : `Last ${n} ${what}s`;
	});

	/**
	 * Each custom column in one form: plain integers when every value is an
	 * integer below ten million, otherwise every value as go test prints it
	 * and the Release table shows it, four significant digits, with seconds
	 * printed back in nanoseconds ("ns/token" for the store's "sec/token").
	 */
	const customColumns = $derived(
		customUnits.map((unit) => {
			const values = rows.map((r) => r.custom.find((c) => c.unit === unit)?.value ?? null);
			const present = values.filter((v) => v !== null);
			const plain = present.every((v) => Number.isInteger(v) && Math.abs(v) < 1e7);
			const ns = !plain && unit.startsWith('sec/');
			const text = (v: number) => (plain ? formatPlain(v) : formatGoTest(ns ? v * 1e9 : v));
			return {
				unit: ns ? 'ns/' + unit.slice(4) : unit,
				cells: values.map((v) => (v === null ? '' : text(v)))
			};
		})
	);

	function tone(r: SiblingRow): 'good' | 'bad' | 'neutral' {
		if (!r.delta?.significant || r.delta.pct === null) return 'neutral';
		return r.delta.pct < 0 ? 'good' : 'bad';
	}

	/** The whole row opens the sub-benchmark; the name is the real link. */
	function open(e: MouseEvent, name: string) {
		if ((e.target as Element).closest('a') || window.getSelection()?.toString()) return;
		goto(href(name), { reset: false });
	}
</script>

<div class="box">
	<table class="t">
		<thead>
			<tr>
				<th class="l">Sub-benchmark</th>
				<th>N</th>
				<th>ns/op</th>
				<th>±</th>
				{#if hasThroughput}<th>MB/s</th>{/if}
				{#each customColumns as c (c.unit)}<th>{c.unit}</th>{/each}
				<th>B/op</th>
				<th>allocs/op</th>
				{#if detail.previous}<th>vs {detail.previous.label}</th><th>p</th>{/if}
				<th>{historyLabel}</th>
			</tr>
		</thead>
		<tbody>
			{#each rows as r, i (r.name)}
				{@const current = r.name === detail.name}
				{@const ci = formatInterval(r.ciPct, detail.samples)}
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
				<tr class:current onclick={(e) => open(e, r.name)}>
					<td class="l">
						<a
							href={href(r.name)}
							data-sveltekit-reset="false"
							aria-current={current ? 'page' : undefined}
						>
							{r.sub}
						</a>
					</td>
					<td class="muted">{r.n}</td>
					<td>{formatNsPerOp(r.secPerOp)}</td>
					<td class="muted" title={ci.title}>{ci.text}</td>
					{#if hasThroughput}
						<td>{r.bytesPerSec === null ? '' : formatMBPerSec(r.bytesPerSec)}</td>
					{/if}
					{#each customColumns as c (c.unit)}<td>{c.cells[i]}</td>{/each}
					<td>{r.bytesPerOp === null ? '' : formatPlain(r.bytesPerOp)}</td>
					<td>{r.allocsPerOp === null ? '' : formatPlain(r.allocsPerOp)}</td>
					{#if detail.previous}
						<td><DeltaChip delta={r.delta} empty="new" /></td>
						<td class="muted">{r.p === null ? '' : r.p.toFixed(3)}</td>
					{/if}
					<td><Sparkline values={r.history} tone={tone(r)} /></td>
				</tr>
			{/each}
		</tbody>
	</table>
</div>

<style>
	.box {
		overflow-x: auto;
	}
	tbody tr {
		cursor: pointer;
	}
	td a {
		color: #202124;
		font-weight: 400;
	}
	tr.current td {
		background: #e8f0fe;
	}
	tr.current td a {
		font-weight: 500;
	}
	tr.current:hover td {
		background: #e8f0fe;
	}
</style>
