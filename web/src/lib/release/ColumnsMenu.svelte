<!--
	Choose columns: a popover with a checkbox per optional column. Esc, Tab
	out of the popover and a click elsewhere close it.
-->
<script lang="ts">
	import { tick } from 'svelte';
	import Chevron from '#lib/ui/Chevron.svelte';
	import { containWheel, placeMenu } from '#lib/ui/menu.ts';

	interface Props {
		columns: readonly { key: string; label: string }[];
		/** Keys of the hidden columns. */
		hidden: string[];
		onchange: (hidden: string[]) => void;
	}

	let { columns, hidden, onchange }: Props = $props();

	const id = $props.id();
	let open = $state(false);
	let root: HTMLSpanElement;
	let trigger: HTMLButtonElement;
	let panel: HTMLDivElement | undefined = $state();
	let placement = $state<{ up: boolean; maxHeight: number } | null>(null);

	async function show() {
		placement = null;
		open = true;
		await tick();
		if (panel) placement = placeMenu(trigger.getBoundingClientRect(), panel.scrollHeight);
		await tick();
		panel?.querySelector('input')?.focus({ preventScroll: true });
	}

	function close(focusButton: boolean) {
		open = false;
		if (focusButton) trigger.focus();
	}

	function set(key: string, visible: boolean) {
		onchange(visible ? hidden.filter((k) => k !== key) : [...hidden.filter((k) => k !== key), key]);
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			close(true);
		}
	}

	function onfocusout(e: FocusEvent) {
		if (open && !root.contains(e.relatedTarget as Node | null)) close(false);
	}
</script>

<svelte:window
	onpointerdown={(e) => {
		if (open && !root.contains(e.target as Node)) close(false);
	}}
/>

<span class="wrap" bind:this={root} {onfocusout}>
	<button
		bind:this={trigger}
		type="button"
		class="btn"
		aria-expanded={open}
		aria-controls={open ? id : undefined}
		onclick={() => (open ? close(true) : show())}
	>
		Choose columns <Chevron dir={open ? 'up' : 'down'} />
	</button>
	{#if open}
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			class="panel"
			class:up={placement?.up}
			{id}
			bind:this={panel}
			style:max-height={placement ? `${placement.maxHeight}px` : undefined}
			{@attach containWheel}
			{onkeydown}
		>
			{#each columns as c (c.key)}
				<label>
					<input
						type="checkbox"
						checked={!hidden.includes(c.key)}
						onchange={(e) => set(c.key, e.currentTarget.checked)}
					/>
					{c.label}
				</label>
			{/each}
		</div>
	{/if}
</span>

<style>
	.wrap {
		position: relative;
		display: inline-block;
	}
	button {
		display: inline-flex;
		align-items: center;
		gap: 4px;
	}
	.panel {
		position: absolute;
		top: 28px;
		right: 0;
		z-index: 5;
		min-width: 200px;
		background: #ffffff;
		border: 1px solid #dadce0;
		border-radius: 4px;
		box-shadow: 0 2px 6px rgba(60, 64, 67, 0.25);
		padding: 4px 0;
		box-sizing: border-box;
		overflow-y: auto;
		overscroll-behavior: contain;
	}
	.panel.up {
		top: auto;
		bottom: 28px;
	}
	label {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 5px 12px;
		font-size: 12px;
		cursor: pointer;
		white-space: nowrap;
	}
	label:hover {
		background: #f1f3f4;
	}
	input {
		margin: 0;
	}
	@media (pointer: coarse) {
		label {
			padding: 10px 12px;
		}
	}
</style>
