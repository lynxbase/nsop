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
		/** A click anywhere on the row outside its links and buttons toggles it too. */
		rowToggle?: boolean;
		children: Snippet;
	}

	let { colspan, open, ontoggle, name, rowToggle = false, children }: Props = $props();

	function onrowclick(e: MouseEvent) {
		if ((e.target as Element).closest('a, button')) return;
		ontoggle();
	}
</script>

<!-- The chevron button is the keyboard control; the row click only widens the target. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<tr class="g" class:toggle={rowToggle} onclick={rowToggle ? onrowclick : undefined}>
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
	.toggle {
		cursor: pointer;
	}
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
