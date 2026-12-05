<!--
	The results panel of the header search: scope chips, grouped results,
	keyboard selection (docs/product.md, "Search"). SearchBox renders it under
	the field and forwards the keys pressed there. It renders nothing yet.
-->
<script lang="ts">
	interface Props {
		/** The text in the search field; the panel may change it (a scope or filter chip). */
		query: string;
		/** True while the field is in use; false after Esc or a click elsewhere. */
		open: boolean;
		/** Closes the panel and leaves the field. */
		onclose: () => void;
	}

	let { query = $bindable(), open, onclose }: Props = $props();

	/**
	 * Handles a key pressed in the search field (arrows, Enter, Shift+Enter).
	 * Returns true when the panel used the key; Esc never reaches it.
	 */
	export function keydown(_e: KeyboardEvent): boolean {
		return false;
	}
</script>
