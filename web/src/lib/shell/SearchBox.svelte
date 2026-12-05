<!--
	The search field of the header. "/" anywhere on the page focuses it,
	unless the reader is typing in another field; Esc leaves it. The results
	belong to SearchPanel, which gets the query and the keys typed here.
-->
<script lang="ts">
	import SearchIcon from '#lib/ui/SearchIcon.svelte';
	import SearchPanel from './SearchPanel.svelte';

	let query = $state('');
	let open = $state(false);
	let root: HTMLDivElement;
	let input: HTMLInputElement;
	let panel: SearchPanel | undefined = $state();

	function typingIn(target: EventTarget | null): boolean {
		return (
			target instanceof HTMLElement &&
			(target.isContentEditable || target.closest('input, textarea, select') !== null)
		);
	}

	function onWindowKeydown(e: KeyboardEvent) {
		if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
		if (typingIn(e.target)) return;
		e.preventDefault();
		input.focus();
		input.select();
	}

	function onWindowPointerdown(e: PointerEvent) {
		if (open && !root.contains(e.target as Node)) open = false;
	}

	function close() {
		open = false;
		input.blur();
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.preventDefault();
			close();
			return;
		}
		if (panel?.keydown(e)) e.preventDefault();
	}
</script>

<svelte:window onkeydown={onWindowKeydown} onpointerdown={onWindowPointerdown} />

<div class="search" bind:this={root}>
	<label>
		<SearchIcon />
		<input
			bind:this={input}
			bind:value={query}
			type="search"
			aria-label="Search benchmarks, functions, releases and queries"
			placeholder="Search benchmarks, functions, releases, queries"
			autocomplete="off"
			spellcheck="false"
			onfocus={() => (open = true)}
			oninput={() => (open = true)}
			{onkeydown}
		/>
		<span class="m key" aria-hidden="true">/</span>
	</label>
	<SearchPanel bind:this={panel} bind:query {open} onclose={close} />
</div>

<style>
	.search {
		position: relative;
		flex: 0 1 440px;
		min-width: 200px;
	}
	label {
		display: flex;
		align-items: center;
		gap: 8px;
		border-radius: 4px;
		padding: 0 6px 0 10px;
		height: 24px;
		background: #2b3a5a;
		color: #d3dbea;
	}
	label:focus-within {
		background: #ffffff;
		color: #5f6368;
		box-shadow: 0 0 0 2px #8ab4f8;
	}
	input {
		flex: 1;
		min-width: 0;
		background: transparent;
		border: 0;
		padding: 1px 2px;
		color: #ffffff;
		font:
			12px Geist,
			Arial,
			sans-serif;
		outline: none;
	}
	.search input:focus-visible {
		outline: none;
	}
	label:focus-within input {
		color: #202124;
	}
	.key {
		font-size: 12px;
		line-height: 14px;
		border: 1px solid currentColor;
		border-radius: 3px;
		padding: 0 5px;
		opacity: 0.8;
	}
	@media (max-width: 760px) {
		.search {
			margin-top: 2px;
		}
		label {
			height: 32px;
		}
	}
</style>
