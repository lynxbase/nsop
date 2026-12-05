<!--
	The profile section of a benchmark: sample type and view toggles, function
	search, flame graph, top table, source view and diff against the previous
	run. View state lives in the URL parameters type, view, fn, zoom and src.
-->
<script lang="ts">
	import type { ProfileType, RunRef } from '#lib/api/types.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';

	interface Props {
		run: RunRef;
		/** The run the diff view compares with; null when there is none. */
		previous: RunRef | null;
		pkg: string;
		/** Benchmark name without the -procs suffix. */
		name: string;
		/** Sample types the benchmark has a profile for. */
		types: ProfileType[];
		/** go test -count of the run. */
		count: number;
	}

	let { run, name, types }: Props = $props();
</script>

<SectionHeading id="profile" title="CPU profile" note="{name}, {run.label}, top-down" />
<EmptyState title="The profile view is not built yet">
	{types.length === 0 ? 'This benchmark has no profile.' : `Profiles: ${types.join(', ')}.`}
</EmptyState>
