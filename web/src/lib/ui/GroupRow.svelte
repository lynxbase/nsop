<!--
	A package row of a .t table (tr.g) with the collapse chevron. Children
	follow the chevron: the package link and its muted summary.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import Chevron from './Chevron.svelte';

	interface Props {
		colspan: number;
		open: boolean;
		ontoggle: () => void;
		/** What the row groups, for the button's name: "pkg/vec". */
		name: string;
		children: Snippet;
	}

	let { colspan, open, ontoggle, name, children }: Props = $props();
</script>

<tr class="g">
	<td class="l" {colspan}>
		<span class="head">
			<button
				type="button"
				aria-expanded={open}
				aria-label="{open ? 'Collapse' : 'Expand'} {name}"
				onclick={ontoggle}
			>
				<Chevron size={12} dir={open ? 'down' : 'right'} />
			</button>
			{@render children()}
		</span>
	</td>
</tr>

<style>
	.head {
		display: inline-flex;
		align-items: center;
		gap: 6px;
	}
	button {
		display: inline-flex;
		padding: 0;
		border: 0;
		background: none;
		color: #5f6368;
		cursor: pointer;
	}
	@media (pointer: coarse) {
		button {
			padding: 8px;
			margin: -8px;
		}
	}
</style>
