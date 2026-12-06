<!--
	The machines a revision ran on, above a run's meta block: a chip per
	machine linking to its run, the run's own selected, and a link to compare
	it with another machine's. Nothing when the revision ran on one machine.
-->
<script lang="ts">
	import type { RunDetail } from '#lib/api/types.ts';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';
	import { compareUrl, releaseUrl } from '#lib/url.ts';

	let { detail }: { detail: RunDetail } = $props();

	const run = $derived(detail.run);
	const other = $derived(detail.machines.find((m) => m.machine.key !== run.machineKey) ?? null);
</script>

{#if detail.machines.length > 1}
	<div class="toolbar">
		<ToggleGroup
			wrap
			label="Machine"
			value={run.machineKey}
			options={detail.machines.map((m) => ({
				value: m.machine.key,
				label: m.machine.label,
				href: releaseUrl(
					{ ref: run.version ?? run.shortCommit, repo: run.repo },
					{ machine: m.machine.key }
				)
			}))}
		/>
		{#if other}
			<a class="note" href={compareUrl({ repo: run.repo, base: other.run.ref, head: run.ref })}>
				Compare with {other.machine.label}
			</a>
		{/if}
	</div>
{/if}

<style>
	.note {
		font-size: 12px;
	}
</style>
