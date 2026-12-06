<!--
	A Select of runs: label, short date, short commit and a note (the kind of
	a nightly or commit run, the status of a run without full results, or
	the role of the run on the other side of a comparison).
-->
<script lang="ts">
	import type { RunRef, RunSummary } from '#lib/api/types.ts';
	import { formatDay } from '#lib/format.ts';
	import Select from './Select.svelte';

	interface Props {
		runs: (RunRef | RunSummary)[];
		/** Ref of the chosen run; empty when none is chosen yet. */
		value: string;
		/** run is null for a ref typed into the "Any commit" field. */
		onselect: (ref: string, run: RunRef | null) => void;
		/** The run on the other side of a comparison, noted in its row: { ref, label: 'head' }. */
		other?: { ref: string; label: string } | null;
		/** Shows a field for any commit, tag, version or branch under the runs. */
		anyCommit?: boolean;
		note?: string;
		/** Accessible name: "Switch version", "Base", "Head". */
		label?: string;
		size?: 'title' | 'plain';
		/** Muted text of the button while no run is chosen: "Choose a run". */
		placeholder?: string;
	}

	let {
		runs,
		value,
		onselect,
		other = null,
		anyCommit = false,
		note = 'Any release, nightly run or commit with a micro benchmark run',
		label = 'Switch version',
		size = 'plain',
		placeholder = ''
	}: Props = $props();

	const id = $props.id();
	const current = $derived(runs.find((r) => r.ref === value) ?? null);
	let typed = $state('');

	/** Whether the runs are of several machines, which each row then names. */
	const machines = $derived(new Set(runs.map((r) => r.machineKey)).size > 1);

	function rowNote(run: RunRef | RunSummary): string {
		const machine = machines ? run.machineKey : '';
		return [statusNote(run), machine].filter((s) => s !== '').join(' · ');
	}

	function statusNote(run: RunRef | RunSummary): string {
		if (run.status === 'partial' && 'benchmarksExpected' in run) {
			return `partial: ${run.benchmarks} of ${run.benchmarksExpected}`;
		}
		if (run.status !== 'ok') return run.status;
		if (other && run.ref === other.ref) return other.label;
		if (run.kind !== 'release') return run.kind;
		return '';
	}

	function submitTyped(e: KeyboardEvent, close: () => void) {
		if (e.key !== 'Enter') return;
		const ref = typed.trim();
		if (!ref) return;
		e.preventDefault();
		close();
		typed = '';
		onselect(ref, null);
	}
</script>

{#snippet anyCommitField({ close }: { close: () => void })}
	<label class="muted" for="{id}-any">Any commit</label>
	<input
		id="{id}-any"
		class="m"
		placeholder="commit, tag, version or branch"
		autocomplete="off"
		spellcheck="false"
		bind:value={typed}
		onkeydown={(e) => submitTyped(e, close)}
	/>
{/snippet}

<Select
	items={runs}
	key={(r) => r.ref}
	{value}
	onselect={(r) => onselect(r.ref, r)}
	{label}
	{note}
	{size}
	width={360}
	columns="110px 56px 64px minmax(0, 1fr)"
	footer={anyCommit ? anyCommitField : undefined}
>
	{#snippet button()}{#if current}{current.label}{:else if value}{value}{:else}<span class="muted">
				{placeholder}
			</span>{/if}{/snippet}
	{#snippet row(run, { selected })}
		<span class="m label" class:selected class:other={other?.ref === run.ref}>{run.label}</span>
		<span class="muted">{formatDay(run.date)}</span>
		<span class="m muted">{run.shortCommit}</span>
		<span class="muted">{rowNote(run)}</span>
	{/snippet}
</Select>

<style>
	.label {
		font-weight: 400;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.label.selected {
		font-weight: 500;
	}
	.label.other {
		color: #5f6368;
	}
	label {
		font-size: 12px;
		white-space: nowrap;
	}
	input {
		flex: 1;
		min-width: 0;
		border: 1px solid #dadce0;
		border-radius: 4px;
		padding: 3px 6px;
		font-size: 12px;
	}
</style>
