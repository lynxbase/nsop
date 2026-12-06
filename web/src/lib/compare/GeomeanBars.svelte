<!--
	Geomean change per package as bars around zero: the better direction to
	the left in green, the worse to the right in red, grey for a package
	without a significant change. Clicking a package calls onpick.
-->
<script lang="ts">
	import { formatDelta, pkgLabel } from '#lib/format.ts';
	import { barScale } from './compare.ts';

	interface Props {
		metric: string;
		higherIsBetter: boolean;
		words: { better: string; worse: string };
		packages: { pkg: string; geomeanPct: number | null; changed: boolean }[];
		onpick: (pkg: string) => void;
	}

	let { metric, higherIsBetter, words, packages, onpick }: Props = $props();

	const scale = $derived(barScale(packages.map((p) => p.geomeanPct)));

	function bar(pct: number, changed: boolean) {
		const better = higherIsBetter ? pct > 0 : pct < 0;
		const color = !changed ? 'grey' : better ? 'good' : 'bad';
		const width = Math.min((Math.abs(pct) / scale) * 50, 50).toFixed(1) + '%';
		return { left: better, color, width };
	}
</script>

<div>
	<div class="title">Geomean {metric} by package</div>
	<div class="rows">
		{#each packages as p (p.pkg)}
			<button
				type="button"
				class="row"
				onclick={() => onpick(p.pkg)}
				title="Go to {pkgLabel(p.pkg)}"
			>
				<span class="m label">{pkgLabel(p.pkg).replace(/^pkg\//, '')}</span>
				<span class="track">
					<span class="zero"></span>
					{#if p.geomeanPct !== null}
						{@const b = bar(p.geomeanPct, p.changed)}
						<span
							class="bar {b.color}"
							style:right={b.left ? '50%' : null}
							style:left={b.left ? null : '50%'}
							style:width={b.width}
						></span>
					{/if}
				</span>
				{#if p.geomeanPct === null}
					<span class="m pct muted">n/a</span>
				{:else}
					<span class="m pct {bar(p.geomeanPct, p.changed).color}">
						{formatDelta(p.geomeanPct)}
					</span>
				{/if}
			</button>
		{/each}
		<div class="row axis">
			<span></span>
			<span class="m ends">
				<span>{higherIsBetter ? '+' : '−'}{scale}%</span>
				<span>{words.better} · 0 · {words.worse}</span>
				<span>{higherIsBetter ? '−' : '+'}{scale}%</span>
			</span>
			<span></span>
		</div>
	</div>
</div>

<style>
	.title {
		font-size: 12px;
		color: #5f6368;
		margin-bottom: 10px;
	}
	.rows {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.row {
		display: grid;
		grid-template-columns: 170px minmax(0, 1fr) 56px;
		gap: 8px;
		align-items: center;
		height: 20px;
	}
	button.row {
		width: 100%;
		padding: 0;
		border: 0;
		background: none;
		font: inherit;
		color: inherit;
		text-align: left;
		cursor: pointer;
	}
	button.row:hover .label {
		color: #1967d2;
	}
	.label {
		font-size: 12px;
		text-align: right;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.track {
		position: relative;
		height: 10px;
		background: #f8f9fa;
	}
	.zero {
		position: absolute;
		left: 50%;
		top: -3px;
		bottom: -3px;
		width: 1px;
		background: #9aa0a6;
	}
	.bar {
		position: absolute;
		top: 1px;
		bottom: 1px;
	}
	.bar.good {
		background: #137333;
	}
	.bar.bad {
		background: #b3261e;
	}
	.bar.grey {
		background: #9aa0a6;
	}
	.pct {
		font-size: 12px;
	}
	.pct.good {
		color: #137333;
	}
	.pct.bad {
		color: #b3261e;
	}
	.pct.grey {
		color: #5f6368;
	}
	.axis {
		height: auto;
		font-size: 12px;
		color: #5f6368;
	}
	.ends {
		display: flex;
		justify-content: space-between;
		gap: 8px;
		white-space: nowrap;
	}
	@media (max-width: 600px) {
		.row {
			grid-template-columns: 90px minmax(0, 1fr) 56px;
		}
	}
</style>
