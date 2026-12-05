<!--
	A .sel button with a menu of choices, as the version pickers. Arrow keys,
	Home and End move, Enter picks, Esc and Tab close, a click outside closes.
	The rows are a listbox; an optional footer under them takes other input
	(the "Any commit" field of RunPicker). The menu opens over the button
	when there is more room there, and its rows scroll inside the window.
-->
<script lang="ts" generics="T">
	import type { Snippet } from 'svelte';
	import { tick } from 'svelte';
	import Chevron from './Chevron.svelte';
	import { containWheel, placeMenu } from './menu.ts';

	interface Props {
		items: T[];
		/** A stable key per item. */
		key: (item: T) => string;
		/** Key of the selected item. */
		value: string | null;
		onselect: (item: T) => void;
		/** Accessible name of the button: "Switch version", "Base". */
		label: string;
		/** Content of the button: the current choice. */
		button: Snippet;
		/** Content of one row. */
		row: Snippet<[T, { selected: boolean }]>;
		/** Muted line above the rows. */
		note?: string;
		/** Under the rows; close() closes the menu. */
		footer?: Snippet<[{ close: () => void }]>;
		/** title: the 13 px medium picker of a title row; plain: a toolbar select. */
		size?: 'title' | 'plain';
		/** Width of the menu in px; narrowed to fit the window. */
		width?: number;
		/** grid-template-columns of a row. */
		columns?: string;
	}

	let {
		items,
		key,
		value,
		onselect,
		label,
		button,
		row,
		note,
		footer,
		size = 'plain',
		width = 360,
		columns = 'minmax(0, 1fr)'
	}: Props = $props();

	const id = $props.id();
	let open = $state(false);
	let active = $state(-1);
	let shift = $state(0);
	let menuWidth = $state(0);
	// Under the button, or over it when there is more room there; null until measured.
	let placement = $state<{ up: boolean; maxHeight: number } | null>(null);
	let root: HTMLSpanElement;
	let trigger: HTMLButtonElement;
	let menu: HTMLDivElement | undefined = $state();
	let list: HTMLDivElement | undefined = $state();

	const selectedIndex = $derived(items.findIndex((it) => key(it) === value));

	async function show(at = selectedIndex) {
		const r = root.getBoundingClientRect();
		// Keep the menu, its 2 px of border included, inside the window on narrow screens.
		menuWidth = Math.min(width, window.innerWidth - 18);
		shift = Math.min(0, window.innerWidth - 8 - (r.left + menuWidth + 2));
		active = at < 0 ? 0 : at;
		placement = null;
		open = true;
		await tick();
		if (menu) placement = placeMenu(trigger.getBoundingClientRect(), menu.scrollHeight);
		await tick();
		list?.focus({ preventScroll: true });
		scrollToActive();
	}

	function close(focusButton = true) {
		open = false;
		if (focusButton) trigger.focus();
	}

	function pick(i: number) {
		const item = items[i];
		if (item === undefined) return;
		close();
		onselect(item);
	}

	function scrollToActive() {
		list?.querySelector(`#${CSS.escape(`${id}-${active}`)}`)?.scrollIntoView({ block: 'nearest' });
	}

	function move(to: number) {
		if (items.length === 0) return;
		active = Math.max(0, Math.min(items.length - 1, to));
		scrollToActive();
	}

	function onButtonKeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			show();
		}
	}

	function onListKeydown(e: KeyboardEvent) {
		switch (e.key) {
			case 'ArrowDown':
				move(active + 1);
				break;
			case 'ArrowUp':
				move(active - 1);
				break;
			case 'Home':
				move(0);
				break;
			case 'End':
				move(items.length - 1);
				break;
			case 'Enter':
			case ' ':
				pick(active);
				break;
			default:
				return;
		}
		e.preventDefault();
	}

	function onMenuKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			close();
		} else if (e.key === 'Tab') {
			close(false);
		}
	}

	function onWindowPointerdown(e: PointerEvent) {
		if (open && !root.contains(e.target as Node)) close(false);
	}
</script>

<svelte:window onpointerdown={onWindowPointerdown} />

<span class="wrap" bind:this={root}>
	<button
		bind:this={trigger}
		type="button"
		class="sel"
		class:title={size === 'title'}
		class:open
		aria-label={label}
		aria-haspopup="listbox"
		aria-expanded={open}
		aria-controls={open ? `${id}-menu` : undefined}
		onclick={() => (open ? close() : show())}
		onkeydown={onButtonKeydown}
	>
		{@render button()}
		<Chevron />
	</button>
	{#if open}
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			bind:this={menu}
			class="menu"
			class:up={placement?.up}
			id="{id}-menu"
			style:width="{menuWidth}px"
			style:left="{shift}px"
			style:max-height={placement ? `${placement.maxHeight}px` : undefined}
			onkeydown={onMenuKeydown}
		>
			{#if note}<div class="note">{note}</div>{/if}
			<div
				bind:this={list}
				class="list"
				role="listbox"
				tabindex="-1"
				aria-label={label}
				aria-activedescendant={active >= 0 ? `${id}-${active}` : undefined}
				onkeydown={onListKeydown}
				{@attach containWheel}
			>
				{#each items as item, i (key(item))}
					{@const selected = key(item) === value}
					<!-- svelte-ignore a11y_click_events_have_key_events -->
					<div
						id="{id}-{i}"
						class="opt"
						class:selected
						class:active={i === active}
						role="option"
						tabindex="-1"
						aria-selected={selected}
						style:grid-template-columns={columns}
						onclick={() => pick(i)}
						onpointermove={() => (active = i)}
					>
						{@render row(item, { selected })}
					</div>
				{/each}
			</div>
			{#if footer}<div class="footer">{@render footer({ close })}</div>{/if}
		</div>
	{/if}
</span>

<style>
	.wrap {
		position: relative;
		display: inline-block;
	}
	button.title {
		font-size: 13px;
		font-weight: 500;
	}
	button.open {
		border-color: #1967d2;
	}
	.menu {
		position: absolute;
		top: 30px;
		z-index: 5;
		background: #ffffff;
		border: 1px solid #dadce0;
		border-radius: 4px;
		box-shadow: 0 2px 6px rgba(60, 64, 67, 0.25);
		padding: 4px 0;
		color: #202124;
		box-sizing: border-box;
		display: flex;
		flex-direction: column;
	}
	.menu.up {
		top: auto;
		bottom: 30px;
	}
	.note {
		flex: none;
		padding: 6px 12px;
		font-size: 12px;
		color: #5f6368;
	}
	.list {
		max-height: min(420px, 60vh);
		min-height: 0;
		overflow-y: auto;
		overscroll-behavior: contain;
		outline: none;
	}
	.opt {
		display: grid;
		gap: 8px;
		padding: 6px 12px;
		font-size: 12px;
		cursor: pointer;
	}
	.opt.active {
		background: #f1f3f4;
	}
	.opt.selected {
		background: #e8f0fe;
	}
	.list:focus-visible .opt.active {
		box-shadow: inset 2px 0 0 #1967d2;
	}
	.footer {
		flex: none;
		border-top: 1px solid #dadce0;
		margin-top: 4px;
		padding: 8px 12px;
		display: flex;
		gap: 8px;
		align-items: center;
	}
	@media (pointer: coarse) {
		.opt {
			padding: 10px 12px;
		}
	}
</style>
