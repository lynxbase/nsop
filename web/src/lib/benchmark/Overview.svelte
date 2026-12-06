<!--
	The three columns under the tabs: what the benchmark measures, how to run
	it locally, and its headline figures against the previous and the oldest
	run.
-->
<script lang="ts">
	import type { BenchmarkDetail, Delta } from '#lib/api/types.ts';
	import {
		formatBenchstat,
		formatInterval,
		formatDelta,
		formatPlain,
		formatSeconds
	} from '#lib/format.ts';
	import Chip from '#lib/ui/Chip.svelte';
	import CodeBox from '#lib/ui/CodeBox.svelte';
	import MetaItem from '#lib/ui/MetaItem.svelte';
	import MetaList from '#lib/ui/MetaList.svelte';
	import { formatInput, formatThroughput, formatValue, metricOf } from './scale.ts';

	let { detail }: { detail: BenchmarkDetail } = $props();

	const stat = (unit: string) => detail.stats.find((s) => s.unit === unit) ?? null;
	const secPerOp = $derived(stat('sec/op'));
	const throughput = $derived(stat('B/s'));
	const bytesPerOp = $derived(stat('B/op'));
	const allocsPerOp = $derived(stat('allocs/op'));
	const custom = $derived(
		detail.stats.filter((s) => !['sec/op', 'B/s', 'B/op', 'allocs/op'].includes(s.unit))
	);

	/** "Pattern.AppendMatches" for a function of the benchmark's own package, the short name otherwise. */
	function functionName(short: string): string {
		const own = detail.pkg.slice(detail.pkg.lastIndexOf('/') + 1) + '.';
		return short.startsWith(own) ? short.slice(own.length) : short;
	}

	/** B/op as the headline prints it: plain below 1 KiB, benchstat's scale above. */
	function bytes(v: number): string {
		return v < 1024 ? formatPlain(v) : formatBenchstat(v, 'B/op');
	}

	const oldest = $derived(
		detail.vsOldest && detail.vsOldest.run.id !== detail.vsPrevious?.run.id ? detail.vsOldest : null
	);
</script>

{#snippet change(delta: Delta)}
	{#if !delta.significant}
		<span class="ink">~</span>{#if delta.pct !== null}{' '}{formatDelta(delta.pct, '−')}{/if}
	{:else if delta.pct === null}
		<span class="ink" title="Significant change from a base of zero">?</span>
	{:else}
		<Chip tone={delta.pct < 0 ? 'good' : 'bad'}>{formatDelta(delta.pct, '−')}</Chip>
	{/if}
{/snippet}

<div class="overview">
	<MetaList>
		{#if detail.test}
			<MetaItem label="Test">
				{#if detail.test.url}
					<a class="m" href={detail.test.url}>{detail.test.file}:{detail.test.line}</a>
				{:else}
					<span class="m">{detail.test.file}:{detail.test.line}</span>
				{/if}
			</MetaItem>
		{/if}
		{#if detail.measures.length > 0}
			<MetaItem label="Measures">
				{#each detail.measures as f, i (f.name)}
					{#if i > 0}{' → '}{/if}{#if f.link?.url}<a class="m" href={f.link.url} title={f.name}>
							{functionName(f.short)}
						</a>{:else}<span class="m" title={f.name}>{functionName(f.short)}</span>{/if}
				{/each}
			</MetaItem>
		{/if}
		{#if detail.caseLine}
			<MetaItem label="Case">
				{#if detail.caseLine.link.url}
					<a class="m" href={detail.caseLine.link.url}>{detail.caseLine.text}</a>
				{:else}
					<span class="m">{detail.caseLine.text}</span>
				{/if}
			</MetaItem>
		{/if}
		{#if detail.inputBytes !== null}
			<MetaItem label="Input">{formatInput(detail.inputBytes)}</MetaItem>
		{/if}
		{#if detail.loop.length > 0}
			<MetaItem label="Loop">
				{#each detail.loop as l, i (i)}
					{#if i > 0}{' · '}{/if}<span class="m nowrap">{l}</span>
				{/each}
			</MetaItem>
		{/if}
	</MetaList>

	<div class="local">
		<div class="muted">Run locally</div>
		<CodeBox variant="command" text={detail.command} />
		<div class="muted">
			Open the profile: <code class="m ink">go tool pprof -http=: cpu.pprof</code>
		</div>
	</div>

	<div class="headline">
		<div class="muted">{detail.name} · median of {detail.samples}</div>
		<div class="figures">
			{#if secPerOp}
				{@const ci = formatInterval(secPerOp.ciPct, detail.samples)}
				<span>
					<span class="m big">{formatSeconds(secPerOp.median)}</span>
					<!-- Without an interval the ± part is left out; the title says why. -->
					<span class="muted" title={ci.title}>/op{ci.text ? ` ±${ci.text}` : ''}</span>
				</span>
			{/if}
			{#if throughput}
				<span><span class="m mid">{formatThroughput(throughput.median)}</span></span>
			{/if}
			{#if bytesPerOp}
				<span>
					<span class="m mid">{bytes(bytesPerOp.median)}</span> <span class="muted">B/op</span>
				</span>
			{/if}
			{#if allocsPerOp}
				<span>
					<span class="m mid">{formatPlain(allocsPerOp.median)}</span>
					<span class="muted">allocs/op</span>
				</span>
			{/if}
			{#each custom as c (c.unit)}
				{@const m = metricOf(c.unit)}
				<span>
					<span class="m mid">{formatValue(c.median, { ...m, suffix: '' })}</span>
					<span class="muted">{c.unit}</span>
				</span>
			{/each}
		</div>
		<div class="vs muted">
			{#if detail.vsPrevious}
				vs {detail.vsPrevious.run.label}: {@render change(detail.vsPrevious.delta)}
				(p={detail.vsPrevious.p.toFixed(3)}, n={detail.vsPrevious.n})
			{:else if detail.previous}
				Not in {detail.previous.label}
			{:else}
				No earlier run to compare with
			{/if}
			{#if oldest}
				· vs {oldest.run.label}: {@render change(oldest.delta)}
			{/if}
		</div>
	</div>
</div>

<style>
	.overview {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(340px, 100%), 1fr));
		gap: 24px;
		padding: 12px 16px 16px;
		border-bottom: 1px solid #dadce0;
	}
	.local {
		display: flex;
		flex-direction: column;
		gap: 6px;
		min-width: 0;
		font-size: 12px;
	}
	.ink {
		color: #202124;
	}
	.nowrap {
		white-space: nowrap;
	}
	.headline {
		font-size: 12px;
		min-width: 0;
	}
	.figures {
		display: flex;
		flex-wrap: wrap;
		gap: 4px 18px;
		align-items: baseline;
		margin-top: 4px;
	}
	.big {
		font-size: 22px;
	}
	.mid {
		font-size: 16px;
	}
	.vs {
		margin-top: 8px;
	}
</style>
