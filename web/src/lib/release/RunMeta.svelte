<!--
	The meta block of the Release screen: what was run and where, the suite
	results of its revision, and the summary against the previous run. A run
	that is not ok shows its status and failure text in place of (or, when
	partial, above) the summary.
-->
<script lang="ts">
	import { page } from '$app/state';
	import type { RunDetail, SuiteFigure } from '#lib/api/types.ts';
	import { formatBytes, formatDelta, formatDuration, formatTimestamp } from '#lib/format.ts';
	import { figureText } from '#lib/systems/view.ts';
	import { compareUrl, systemsUrl } from '#lib/url.ts';
	import { splitFlags } from './runs.ts';
	import Chip from '#lib/ui/Chip.svelte';
	import MetaItem from '#lib/ui/MetaItem.svelte';
	import MetaList from '#lib/ui/MetaList.svelte';

	let { detail }: { detail: RunDetail } = $props();

	const run = $derived(detail.run);
	const previous = $derived(detail.previous);
	const summary = $derived(detail.summary);
	const tagUrl = $derived(
		run.tag && detail.repo.url ? `${detail.repo.url}/releases/tag/${run.tag}` : null
	);
	const compareWithPrevious = $derived(
		compareUrl({ repo: run.repo, base: previous?.ref, head: run.ref })
	);

	const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;
	const duration = $derived(
		[
			run.durationSec === null ? null : formatDuration(run.durationSec),
			run.packages > 0 ? plural(run.packages, 'package') : null,
			run.benchmarksExpected > run.benchmarks
				? `${run.benchmarks} of ${plural(run.benchmarksExpected, 'benchmark')}`
				: run.benchmarks > 0
					? plural(run.benchmarks, 'benchmark')
					: null
		]
			.filter((s) => s !== null)
			.join(' · ') || '–'
	);
	const trigger = $derived([run.trigger, run.triggeredBy].filter((s) => s).join(' · ') || '–');
	const cpu = $derived([run.machine.cpu, run.machine.type].filter((s) => s).join(' · '));

	const env = $derived(run.environment);
	/** The facts the environment ID is made of, and the others, one per line, for its title. */
	const envFacts = $derived(
		[
			env.name && `name ${env.name}`,
			env.machineType && `machine type ${env.machineType}`,
			env.cpu && `CPU ${env.cpu}`,
			env.cores !== null && `${env.cores} cores`,
			env.memoryBytes !== null && `memory ${formatBytes(env.memoryBytes, 0)}`,
			env.os && env.arch && `${env.os}/${env.arch}`,
			env.nodes > 1 && `${env.nodes} nodes`,
			env.osVersion,
			env.kernel && `kernel ${env.kernel}`,
			env.disk && `disk ${env.disk}`,
			env.note
		]
			.filter((s) => s)
			.join('\n')
	);

	/** Suite results of the run's revision, matched or not; not-run figures say nothing here. */
	const figures = $derived((detail.suites ?? []).filter((f) => f.state !== 'not-run'));
	function suiteTitle(key: string): string {
		const repo = (page.data.suites ?? []).find(
			(r) => r.repo.toLowerCase() === run.repo.toLowerCase()
		);
		return repo?.suites.find((s) => s.key === key)?.title ?? key;
	}
	const figureHref = (f: SuiteFigure) =>
		systemsUrl(f.suite, {
			repo: run.repo,
			scale: f.scale,
			machine: f.machine?.key,
			version: run.version ?? run.shortCommit
		});

	function tone(pct: number | null): string {
		if (pct === null || Math.abs(pct) < 0.05) return '';
		return pct < 0 ? 'good' : 'bad';
	}

	const change = (pct: number | null) => (pct === null ? 'n/a' : formatDelta(pct, '−'));

	/** Shares of the faster, unchanged and slower benchmarks, in percent. */
	const bar = $derived.by(() => {
		if (!summary) return null;
		const total = summary.faster + summary.unchanged + summary.slower;
		if (total === 0) return null;
		return [summary.faster, summary.unchanged, summary.slower].map((n) => (n / total) * 100);
	});
</script>

<div class="blocks">
	<MetaList>
		<MetaItem label="Repository">
			{#if detail.repo.url}
				<a class="m" href={detail.repo.url}>{detail.repo.slug}</a>
			{:else}
				<span class="m">{detail.repo.slug}</span>
			{/if}
			<span class="muted">· Go</span>
		</MetaItem>
		<MetaItem label={run.kind === 'release' ? 'Release' : 'Run'}>
			{#if tagUrl}<a href={tagUrl}>{run.label}</a>{:else}{run.label}{/if}
			{#if previous}
				<span class="muted">· previous <a href={compareWithPrevious}>{previous.label}</a></span>
			{/if}
		</MetaItem>
		<MetaItem label="Commit">
			{#if run.commitUrl}
				<a class="m" href={run.commitUrl}>{run.commit.slice(0, 12)}</a>
			{:else}
				<span class="m">{run.commit.slice(0, 12)}</span>
			{/if}
		</MetaItem>
		{#if run.kind === 'release'}
			<MetaItem label="Released">{formatTimestamp(run.date)}</MetaItem>
		{:else}
			<MetaItem label="Started">{formatTimestamp(run.startedAt)}</MetaItem>
		{/if}
		<MetaItem label="Triggered by">{trigger}</MetaItem>
		<MetaItem label="Runner">
			<span class="m">{run.runner.name}</span>
			{#if run.runner.note}<span class="muted">· {run.runner.note}</span>{/if}
		</MetaItem>
	</MetaList>
	<MetaList>
		<MetaItem label="Go">
			<span class="m">{run.go.version} {run.go.goos}/{run.go.goarch}</span>
		</MetaItem>
		<MetaItem label="CPU">{cpu}</MetaItem>
		<MetaItem label="GOMAXPROCS"><span class="m">{run.gomaxprocs}</span></MetaItem>
		<MetaItem label="Flags">
			<span class="m">
				{#each splitFlags(run.flags) as f, i (i)}{i > 0 ? ' ' : ''}<span class="flag">
						{f}
					</span>{/each}
			</span>
		</MetaItem>
		<MetaItem label="Duration">{duration}</MetaItem>
		<MetaItem label="Environment">
			<span class="m" title={envFacts}>{env.id}</span>
			<span class="muted">· {env.machine === env.id ? cpu : env.machine}</span>
		</MetaItem>
		{#if figures.length > 0}
			<MetaItem label="Suites">
				<span class="figures-list">
					{#each figures as f (f.suite + ' ' + f.scale)}
						<a class:muted-link={f.state === 'other-environment'} href={figureHref(f)}>
							{figureText(f, suiteTitle(f.suite))}
						</a>
					{/each}
				</span>
			</MetaItem>
		{/if}
	</MetaList>
	<div class="summary">
		{#if run.status !== 'ok'}
			<div class="status">
				<span class="chip-cell"><Chip status={run.status} /></span>
				{#if run.failure}<span>{run.failure}</span>{/if}
			</div>
		{/if}
		{#if summary && bar}
			<div class="muted">Against {summary.base.label} · benchstat, p &lt; {summary.alpha}</div>
			<div class="figures">
				<span class="pair">
					<span class="m big {tone(summary.geomean.secPerOp)}">
						{change(summary.geomean.secPerOp)}
					</span>
					<span class="muted">geomean sec/op</span>
				</span>
				<span class="pair small">
					<span class="m">{change(summary.geomean.bytesPerOp)}</span>
					<span class="muted">B/op</span>
				</span>
				<span class="pair small">
					<span class="m">{change(summary.geomean.allocsPerOp)}</span>
					<span class="muted">allocs/op</span>
				</span>
			</div>
			<div
				class="bar"
				role="img"
				aria-label="{summary.faster} faster, {summary.unchanged} no change, {summary.slower} slower"
			>
				<div style:width="{bar[0]}%" style:background="#137333"></div>
				<div style:width="{bar[1]}%" style:background="#dadce0"></div>
				<div style:width="{bar[2]}%" style:background="#b3261e"></div>
			</div>
			<div class="counts">
				<span><span class="m good">{summary.faster}</span> faster</span>
				<span><span class="m">{summary.unchanged}</span> no change</span>
				<span><span class="m bad">{summary.slower}</span> slower</span>
				<a class="other" href={compareUrl({ repo: run.repo, head: run.ref })}>
					Compare with another release
				</a>
			</div>
		{:else if run.status === 'ok' || run.status === 'partial'}
			<div class="muted">No previous run to compare with.</div>
		{/if}
	</div>
</div>

<style>
	.figures-list {
		display: flex;
		flex-direction: column;
	}
	/* A result of another environment: still a link, in grey like the Releases cell. */
	.muted-link {
		color: #5f6368;
	}
	.summary {
		font-size: 12px;
	}
	/* A flag moves to the next line whole; only one wider than the line breaks. */
	.flag {
		display: inline-block;
		max-width: 100%;
		overflow-wrap: anywhere;
	}
	.chip-cell {
		flex: none;
	}
	.status {
		display: flex;
		align-items: baseline;
		gap: 8px;
		margin-bottom: 8px;
		overflow-wrap: anywhere;
	}
	/* The figures wrap as whole items, each line starting at the left edge. */
	.figures {
		display: flex;
		align-items: baseline;
		gap: 8px 20px;
		margin-top: 4px;
		flex-wrap: wrap;
	}
	.big {
		font-size: 22px;
	}
	.pair {
		display: inline-flex;
		align-items: baseline;
		gap: 8px;
		white-space: nowrap;
	}
	.small .m {
		font-size: 14px;
	}
	.bar {
		display: flex;
		height: 8px;
		border-radius: 2px;
		overflow: hidden;
		margin: 6px 0 8px;
	}
	.counts {
		display: flex;
		gap: 16px;
		flex-wrap: wrap;
	}
	.other {
		margin-left: auto;
	}
</style>
