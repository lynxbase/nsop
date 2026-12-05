<!--
	The go test output of the call that produced the benchmark, and the code
	of its Benchmark function with the line of its case highlighted. Line
	numbers link to GitHub at the run's commit.
-->
<script lang="ts">
	import { rawUrl } from '#lib/api/client.ts';
	import type { BenchmarkDetail } from '#lib/api/types.ts';
	import CodeBox from '#lib/ui/CodeBox.svelte';

	let { detail }: { detail: BenchmarkDetail } = $props();

	const source = $derived(detail.source);
	const fileUrl = $derived(source?.link.url ? source.link.url.split('#')[0] : null);
	const endLine = $derived(source ? source.startLine + source.lines.length - 1 : 0);
	const caseLine = $derived(
		detail.caseLine && detail.caseLine.link.path === source?.link.path
			? detail.caseLine.link.line
			: null
	);
</script>

<div class="cols outsrc">
	<div>
		<div class="caption muted">
			<span>go test output, {detail.samples} runs</span>
			<a href={rawUrl(detail.run.ref) + '?inline=1'}>Full output of {detail.run.label}</a>
		</div>
		<CodeBox variant="output" text={detail.output} />
	</div>
	<div>
		<div class="caption muted">
			<span>Benchmark</span>
			{#if source && source.link.url}
				<a href={source.link.url}>
					{source.link.file}:{source.startLine}–{endLine} on GitHub
				</a>
			{/if}
		</div>
		{#if source}
			<div class="code">
				<table class="t">
					<tbody>
						{#each source.lines as text, i (i)}
							{@const n = source.startLine + i}
							<tr class:hot={n === caseLine}>
								<td class="n">
									{#if fileUrl}<a href="{fileUrl}#L{n}">{n}</a>{:else}{n}{/if}
								</td>
								<td class="l src">{text}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<p class="muted none">The run did not capture the source of this benchmark.</p>
		{/if}
	</div>
</div>

<style>
	.outsrc {
		padding: 0 16px 16px;
	}
	.caption {
		display: flex;
		gap: 12px;
		flex-wrap: wrap;
		font-size: 12px;
		margin-bottom: 6px;
	}
	.caption a {
		margin-left: auto;
	}
	.code {
		overflow-x: auto;
		border: 1px solid #dadce0;
		border-radius: 4px;
	}
	.n {
		width: 36px;
	}
	.n,
	.n a {
		color: #5f6368;
	}
	.src {
		white-space: pre;
		tab-size: 4;
	}
	tr.hot td {
		background: #fef7e0;
	}
	tr:last-child td {
		border-bottom: 0;
	}
	.none {
		font-size: 12px;
		margin: 0;
	}
</style>
