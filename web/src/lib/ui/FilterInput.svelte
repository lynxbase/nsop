<!--
	The bordered filter field of the toolbars ("Filter by version or commit",
	"Filter this table (regexp)"), with the search icon.
-->
<script lang="ts">
	import SearchIcon from './SearchIcon.svelte';

	interface Props {
		value: string;
		placeholder: string;
		/** Accessible name: "Filter releases". */
		label: string;
		oninput?: (value: string) => void;
		/** Marks the field red, for an invalid regexp. */
		invalid?: boolean;
		/** Width of the text field in pixels; 220 when not given. */
		width?: number;
	}

	let {
		value = $bindable(),
		placeholder,
		label,
		oninput,
		invalid = false,
		width
	}: Props = $props();
</script>

<label class:invalid>
	<SearchIcon />
	<input
		bind:value
		aria-label={label}
		aria-invalid={invalid || undefined}
		{placeholder}
		autocomplete="off"
		spellcheck="false"
		style:width={width === undefined ? undefined : `${width}px`}
		oninput={() => oninput?.(value)}
	/>
</label>

<style>
	label {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		border: 1px solid #dadce0;
		border-radius: 4px;
		padding: 0 8px;
		height: 26px;
		color: #5f6368;
		max-width: 100%;
	}
	label:focus-within {
		outline: 2px solid #1967d2;
		outline-offset: 2px;
	}
	label.invalid {
		border-color: #b3261e;
	}
	input {
		border: 0;
		outline: none;
		font:
			12px 'Geist Mono',
			monospace;
		width: 220px;
		min-width: 0;
		color: #202124;
		padding: 1px 2px;
	}
	label input:focus-visible {
		outline: none;
	}
	@media (pointer: coarse) {
		label {
			height: 34px;
		}
	}
</style>
