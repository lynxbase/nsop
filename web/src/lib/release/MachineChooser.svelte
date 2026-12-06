<!--
	The machine chips of the Releases controls: one per machine of the
	repositories shown, with its runs in the title. Nothing when they have one.
-->
<script lang="ts">
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';
	import type { MachineView } from './runs.ts';

	let { view }: { view: MachineView } = $props();
</script>

{#if view.selected}
	<ToggleGroup
		wrap
		label="Machine"
		param="machine"
		defaultValue={view.fallback ?? undefined}
		value={view.selected}
		options={view.machines.map((m) => ({
			value: m.key,
			label: m.label,
			title: m.runs === 1 ? '1 run' : `${m.runs} runs`
		}))}
	/>
{/if}
