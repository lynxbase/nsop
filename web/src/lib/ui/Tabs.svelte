<!--
	The page tab bar ("All benchmarks 142 / Changed 32", "Overview / CPU
	profile"). Each tab is a link that sets one query parameter and keeps the
	others; the first tab is the default and leaves the parameter out. A tab
	with its own href links there instead (suites, sibling queries). A tab
	with a menu opens a short list of values for the same parameter (the
	custom metrics of Compare); it is on when one of them is.
-->
<script lang="ts">
	import { page } from '$app/state';
	import { tick } from 'svelte';
	import { withParams } from '#lib/url.ts';
	import Chevron from './Chevron.svelte';
	import { containWheel, placeMenu } from './menu.ts';

	interface Tab {
		key: string;
		label: string;
		count?: number | string | null;
		href?: string;
		menu?: { key: string; label: string }[];
	}

	interface Props {
		tabs: Tab[];
		/** Key of the current tab. */
		active: string;
		/** Query parameter the tabs set. */
		param?: string;
		/** Accessible name of the tab bar. */
		label?: string;
	}

	let { tabs, active, param = 'tab', label = 'View' }: Props = $props();

	const id = $props.id();

	function href(t: { key: string; href?: string }): string {
		return t.href ?? withParams(page.url, { [param]: t.key === tabs[0].key ? null : t.key });
	}

	function isOn(t: Tab): boolean {
		return t.key === active || (t.menu?.some((m) => m.key === active) ?? false);
	}

	// The open menu, placed under its tab, or over it when there is more room
	// there. It is fixed to the window because the bar scrolls sideways on
	// phones and would clip it; a menu taller than the room scrolls in itself.
	let open: {
		tab: Tab;
		button: HTMLButtonElement;
		left: number;
		rect: DOMRect;
		up: boolean;
		maxHeight: number | null;
	} | null = $state(null);
	let menu: HTMLDivElement | undefined = $state();

	async function toggle(tab: Tab, button: HTMLButtonElement) {
		if (open?.tab.key === tab.key) return close();
		const rect = button.getBoundingClientRect();
		const left = Math.min(rect.left, window.innerWidth - 200);
		open = { tab, button, left, rect, up: false, maxHeight: null };
		await tick();
		if (!menu || !open) return;
		open = { ...open, ...placeMenu(rect, menu.scrollHeight) };
		await tick();
		const links = menuLinks();
		focusLink(links.find((a) => a.classList.contains('on')) ?? links[0], 'center');
	}

	function close(focusButton = false) {
		if (focusButton) open?.button.focus();
		open = null;
	}

	function menuLinks(): HTMLAnchorElement[] {
		return [...(menu?.querySelectorAll('a') ?? [])];
	}

	/** Focuses a link and scrolls the menu, not the page, to show it. */
	function focusLink(a: HTMLAnchorElement | undefined, block: 'center' | 'nearest' = 'nearest') {
		if (!a || !menu) return;
		a.focus({ preventScroll: true });
		const top = a.offsetTop;
		const bottom = top + a.offsetHeight;
		if (block === 'center') menu.scrollTop = top - (menu.clientHeight - a.offsetHeight) / 2;
		else if (top < menu.scrollTop) menu.scrollTop = top;
		else if (bottom > menu.scrollTop + menu.clientHeight) {
			menu.scrollTop = bottom - menu.clientHeight;
		}
	}

	/** The next link after the focused one whose label starts with the typed letter. */
	function linkByLetter(links: HTMLAnchorElement[], i: number, letter: string) {
		const l = letter.toLowerCase();
		for (let n = 1; n <= links.length; n++) {
			const a = links[(i + n) % links.length];
			if (a.textContent?.trim().toLowerCase().startsWith(l)) return a;
		}
		return undefined;
	}

	function onMenuKeydown(e: KeyboardEvent) {
		const links = menuLinks();
		const i = links.indexOf(document.activeElement as HTMLAnchorElement);
		if (e.key === 'Escape') close(true);
		else if (e.key === 'ArrowDown') focusLink(links[Math.min(i + 1, links.length - 1)]);
		else if (e.key === 'ArrowUp') focusLink(links[Math.max(i - 1, 0)]);
		else if (e.key === 'Home') focusLink(links[0]);
		else if (e.key === 'End') focusLink(links[links.length - 1]);
		else if (e.key.length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey && !e.altKey) {
			focusLink(linkByLetter(links, i, e.key));
		} else return;
		e.preventDefault();
	}

	function onWindowPointerdown(e: PointerEvent) {
		const t = e.target as Node;
		if (open && !menu?.contains(t) && !open.button.contains(t)) close();
	}
</script>

<svelte:window
	onpointerdown={onWindowPointerdown}
	onresize={() => close()}
	onscroll={() => open && close()}
/>

<nav aria-label={label}>
	{#each tabs as t (t.key)}
		{@const on = isOn(t)}
		{#if t.menu}
			<button
				type="button"
				class="tab"
				class:on
				aria-current={on ? 'page' : undefined}
				aria-expanded={open?.tab.key === t.key}
				aria-controls={open?.tab.key === t.key ? `${id}-menu` : undefined}
				onclick={(e) => toggle(t, e.currentTarget)}
			>
				{t.label}{#if t.count !== undefined && t.count !== null}{' '}<span class="m count">
						{t.count}
					</span>{/if}
				<Chevron dir={open?.tab.key === t.key ? 'up' : 'down'} />
			</button>
		{:else}
			<a
				href={href(t)}
				class="tab"
				class:on
				aria-current={on ? 'page' : undefined}
				data-sveltekit-reset={t.href ? undefined : 'false'}
			>
				{t.label}{#if t.count !== undefined && t.count !== null}{' '}<span class="m count">
						{t.count}
					</span>{/if}
			</a>
		{/if}
	{/each}
</nav>

{#if open?.tab.menu}
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div
		bind:this={menu}
		id="{id}-menu"
		class="menu"
		class:up={open.up}
		style:left="{open.left}px"
		style:top={open.up ? undefined : `${open.rect.bottom}px`}
		style:bottom={open.up ? `${window.innerHeight - open.rect.top}px` : undefined}
		style:max-height={open.maxHeight === null ? undefined : `${open.maxHeight}px`}
		{@attach containWheel}
		onkeydown={onMenuKeydown}
		onfocusout={(e) => {
			const to = e.relatedTarget as Node | null;
			if (to && !menu?.contains(to) && !open?.button.contains(to)) close();
		}}
	>
		{#each open.tab.menu as m (m.key)}
			<a
				href={href(m)}
				class="m"
				class:on={m.key === active}
				aria-current={m.key === active ? 'page' : undefined}
				data-sveltekit-reset="false"
				onclick={() => close()}
			>
				{m.label}
			</a>
		{/each}
	</div>
{/if}

<style>
	nav {
		display: flex;
		gap: 4px;
		padding: 0 16px;
		border-bottom: 1px solid #dadce0;
		background: #f8f9fa;
		flex-wrap: wrap;
	}
	.tab {
		padding: 10px 20px 8px;
		font-size: 13px;
		text-decoration: none;
		color: #5f6368;
		border-bottom: 2px solid transparent;
		white-space: nowrap;
	}
	button.tab {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		margin: 0;
		border: 0;
		border-bottom: 2px solid transparent;
		background: none;
		font-family: inherit;
		cursor: pointer;
	}
	.tab:hover {
		color: #202124;
	}
	.tab.on {
		color: #202124;
		border-bottom-color: #1967d2;
		font-weight: 500;
	}
	.count {
		font-size: 12px;
		color: #5f6368;
		font-weight: 400;
	}
	.menu {
		position: fixed;
		z-index: 30;
		min-width: 160px;
		margin-top: 2px;
		background: #ffffff;
		border: 1px solid #dadce0;
		border-radius: 4px;
		box-shadow: 0 2px 6px rgba(60, 64, 67, 0.25);
		padding: 4px 0;
		box-sizing: border-box;
		overflow-y: auto;
		overscroll-behavior: contain;
	}
	.menu.up {
		margin: 0 0 2px;
	}
	.menu a {
		display: block;
		padding: 6px 12px;
		font-size: 12px;
		color: #202124;
		background-image: none;
	}
	.menu a:hover,
	.menu a:focus-visible {
		background: #f1f3f4;
	}
	.menu a.on {
		background: #e8f0fe;
		font-weight: 500;
	}
	.menu a:focus-visible {
		outline-offset: -2px;
	}
	/* On phones the tabs stay on one line and scroll inside the bar. */
	@media (max-width: 600px) {
		nav {
			flex-wrap: nowrap;
			overflow-x: auto;
			scrollbar-width: none;
			padding: 0 4px;
		}
		.tab {
			padding: 12px 12px 10px;
		}
	}
</style>
