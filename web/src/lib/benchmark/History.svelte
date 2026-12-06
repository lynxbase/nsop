<!--
	The History section: the chosen metric by release with its steps, and the
	samples of this run and the previous one. The metric toggle sets the
	metric parameter.
-->
<script lang="ts">
	import type { BenchmarkDetail, HistoryStep, RunRef } from '#lib/api/types.ts';
	import { formatDelta } from '#lib/format.ts';
	import { compareUrl } from '#lib/url.ts';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';
	import HistoryChart from './HistoryChart.svelte';
	import SamplesChart from './SamplesChart.svelte';
	import { median, metricsOf } from './scale.ts';

	interface Props {
		detail: BenchmarkDetail;
		/** Unit from the metric parameter; sec/op when the benchmark lacks it. */
		unit: string;
		/** This benchmark's page in another run. */
		href: (address: string) => string;
	}

	let { detail, unit, href }: Props = $props();

	const metrics = $derived(metricsOf(detail.stats.map((s) => s.unit)));
	const metric = $derived(metrics.find((m) => m.unit === unit) ?? metrics[0]);

	/**
	 * The history from the first release with a value of the metric to this
	 * run; a release in between without one keeps its place as a gap.
	 */
	const history = $derived.by(() => {
		const first = detail.history.findIndex((h) => h.metrics[metric.unit] !== undefined);
		return first > 0 ? detail.history.slice(first) : detail.history;
	});

	const points = $derived(
		history.map((h) => ({
			run: h.run,
			value: h.metrics[metric.unit] ?? null,
			href: href(h.run.address)
		}))
	);

	/** Steps are changes of sec/op, so they mark only that chart. */
	const steps = $derived(
		metric.unit !== 'sec/op'
			? []
			: detail.steps.flatMap((s) => {
					const at = history.findIndex((h) => h.run.ref === s.ref);
					if (at < 1) return [];
					return [{ at, pct: s.pct, ...stepLabel(s, history[at - 1].run, history[at].run) }];
				})
	);

	/**
	 * "#232 Match phrases by words in order: −54.5%" for a step with one
	 * commit, linked to the commit on GitHub; "3 commits: −33.6%" linked to
	 * Compare of the range otherwise, and without a GitHub name.
	 */
	function stepLabel(
		s: HistoryStep,
		from: RunRef,
		to: RunRef
	): { text: string; href: string; title: string } {
		const pct = formatDelta(s.pct, '−');
		const base = from.ref;
		const range = compareUrl({ repo: detail.run.repo, base: from.address, head: to.address });
		if (s.commits.length === 1) {
			const c = s.commits[0];
			const pr = /\s*\(#(\d+)\)$/.exec(c.subject);
			const text = pr ? `#${pr[1]} ${c.subject.slice(0, pr.index)}` : `${c.short} ${c.subject}`;
			return {
				text: `${text}: ${pct}`,
				href: c.url ?? range,
				title: `${c.short} ${c.subject}: ${pct}`
			};
		}
		const n = s.commits.length || s.rangeSize;
		const title =
			s.commits.length > 0 && s.commits.length < s.rangeSize
				? `${s.commits.length} of ${s.rangeSize} commits from ${base} to ${s.ref} touched files in this benchmark's profile`
				: `${s.rangeSize} commits from ${base} to ${s.ref}`;
		return {
			text: `${n} commits: ${pct}`,
			href: range,
			title
		};
	}

	const samples = $derived(detail.distributions.find((d) => d.unit === metric.unit) ?? null);
	const rows = $derived.by(() => {
		if (!samples) return [];
		const out = [];
		if (samples.base && samples.base.length > 0 && detail.previous) {
			const values = samples.base;
			out.push({ label: detail.previous.label, values, median: median(values), base: true });
		}
		const values = samples.head;
		out.push({ label: detail.run.label, values, median: median(values), base: false });
		return out;
	});
</script>

<SectionHeading title="History" />
<div class="history">
	<div>
		<div class="bar">
			<span class="muted">{metric.unit} by release, 95% CI</span>
			<div class="spacer"></div>
			<ToggleGroup
				label="Metric"
				param="metric"
				defaultValue="sec/op"
				value={metric.unit}
				options={metrics.map((m) => ({ value: m.unit, label: m.label }))}
				wrap
			/>
		</div>
		<HistoryChart
			{points}
			{steps}
			{metric}
			label="{metric.unit} of {detail.name} over {points.length} runs"
		/>
	</div>
	<div>
		<div class="caption muted">
			Samples, {rows.map((r) => r.label).join(' and ')} (bar is the median)
		</div>
		{#if rows.length > 0}
			<SamplesChart
				{rows}
				{metric}
				label="{metric.unit} samples of {detail.name} in {rows.map((r) => r.label).join(' and ')}"
			/>
		{/if}
	</div>
</div>

<style>
	.history {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(420px, 100%), 1fr));
		gap: 32px;
		padding: 0 16px 8px;
	}
	.history > div {
		min-width: 0;
	}
	.bar {
		display: flex;
		gap: 8px;
		align-items: center;
		font-size: 12px;
		margin-bottom: 4px;
		flex-wrap: wrap;
	}
	.caption {
		font-size: 12px;
		margin-bottom: 4px;
		padding: 4px 0;
	}
</style>
