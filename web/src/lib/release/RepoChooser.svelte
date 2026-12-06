<!--
	The Repositories chooser of the Releases page: a multi-select combobox.
	The field holds a chip per chosen repository (the first and "+N" while
	the field is not in use) and a text field; the menu lists the chosen
	ones, then the most recently active others or, while typing, those whose
	slug holds the text. Arrows move, Enter and Space tick, Backspace in the
	empty field removes the last chip, Esc closes. Focus stays in the text
	field; the rows are the options of its listbox.
-->
<script lang="ts">
	import { tick } from 'svelte';
	import type { Repository } from '#lib/api/types.ts';
	import { formatDate, formatDay } from '#lib/format.ts';
	import { sameSlug } from '#lib/repos.ts';
	import Chevron from '#lib/ui/Chevron.svelte';
	import { containWheel, placeMenu } from '#lib/ui/menu.ts';

	interface Props {
		/** Every repository, most recently active first. */
		repositories: Repository[];
		/** Slugs of the chosen repositories, in the order they were chosen. */
		value: string[];
		onchange: (slugs: string[]) => void;
		/** The text of the empty field: "All repositories". */
		placeholder: string;
	}

	let { repositories, value, onchange, placeholder }: Props = $props();

	/** Rows of Recent before "Show all repositories". */
	const recentRows = 8;
	const activeDays = 30;
	const width = 340;

	const id = $props.id();
	let root: HTMLDivElement;
	let field: HTMLDivElement;
	let input: HTMLInputElement;
	let menu: HTMLDivElement | undefined = $state();

	let open = $state(false);
	let inUse = $state(false);
	let text = $state('');
	let active = $state(0);
	let activeOnly = $state(true);
	let showAll = $state(false);
	let menuWidth = $state(width);
	let shift = $state(0);
	let placement = $state<{ up: boolean; maxHeight: number } | null>(null);

	const chosen = $derived(
		value.map(
			(slug): Repository =>
				repositories.find((r) => sameSlug(r.slug, slug)) ?? {
					slug,
					module: '',
					github: null,
					url: null,
					runs: 0,
					lastRunAt: '',
					machines: [],
					defaultMachine: ''
				}
		)
	);
	const query = $derived(text.trim().toLowerCase());
	const others = $derived(repositories.filter((r) => !value.some((s) => sameSlug(s, r.slug))));
	const since = $derived(Date.now() - activeDays * 24 * 3600 * 1000);
	const recent = (r: Repository) => !activeOnly || Date.parse(r.lastRunAt) >= since;
	const candidates = $derived(
		others.filter((r) => recent(r) && (query === '' || r.slug.toLowerCase().includes(query)))
	);
	const listed = $derived(query === '' && !showAll ? candidates.slice(0, recentRows) : candidates);
	const rows = $derived([...chosen, ...listed]);
	const everyListed = $derived(listed.length === others.length);

	function dateOf(r: Repository): string {
		if (!r.lastRunAt) return '';
		const thisYear = new Date().getFullYear().toString();
		return r.lastRunAt.startsWith(thisYear) ? formatDay(r.lastRunAt) : formatDate(r.lastRunAt);
	}

	async function show() {
		if (open) return;
		const r = root.getBoundingClientRect();
		// The menu, its 2 px of border included, stays inside the window.
		menuWidth = Math.min(width, window.innerWidth - 18);
		shift = Math.min(0, window.innerWidth - 8 - (r.left + menuWidth + 2));
		active = Math.min(active, Math.max(0, rows.length - 1));
		placement = null;
		open = true;
		await tick();
		if (menu) placement = placeMenu(field.getBoundingClientRect(), menu.scrollHeight);
	}

	function close() {
		open = false;
		text = '';
		showAll = false;
	}

	function toggle(r: Repository) {
		const on = value.some((s) => sameSlug(s, r.slug));
		onchange(on ? value.filter((s) => !sameSlug(s, r.slug)) : [...value, r.slug]);
		if (!on) text = '';
	}

	function remove(slug: string) {
		onchange(value.filter((s) => !sameSlug(s, slug)));
	}

	async function move(to: number) {
		if (rows.length === 0) return;
		active = Math.max(0, Math.min(rows.length - 1, to));
		await tick();
		document.getElementById(`${id}-${active}`)?.scrollIntoView({ block: 'nearest' });
	}

	function onkeydown(e: KeyboardEvent) {
		switch (e.key) {
			case 'ArrowDown':
				if (!open) show();
				else move(active + 1);
				break;
			case 'ArrowUp':
				if (!open) show();
				else move(active - 1);
				break;
			case 'Home':
			case 'End':
				if (!open || text !== '') return;
				move(e.key === 'Home' ? 0 : rows.length - 1);
				break;
			case 'Enter':
			case ' ':
				if (!open) {
					if (e.key === ' ' && text !== '') return;
					show();
				} else if (rows[active]) {
					toggle(rows[active]);
				} else return;
				break;
			case 'Backspace':
				if (text !== '' || value.length === 0) return;
				remove(value[value.length - 1]);
				break;
			case 'Escape':
				if (!open) return;
				e.stopPropagation();
				close();
				break;
			default:
				return;
		}
		e.preventDefault();
	}

	function oninput() {
		active = value.length;
		show();
	}

	function onfocusout(e: FocusEvent) {
		if (!root.contains(e.relatedTarget as Node | null)) {
			inUse = false;
			close();
		}
	}

	function onWindowPointerdown(e: PointerEvent) {
		if (open && !root.contains(e.target as Node)) close();
	}

	// A click on a row or chip keeps the focus in the text field.
	const keepFocus = (e: MouseEvent) => e.preventDefault();
</script>

<svelte:window onpointerdown={onWindowPointerdown} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	class="chooser"
	class:in-use={inUse}
	bind:this={root}
	onfocusin={() => (inUse = true)}
	{onfocusout}
	onmousedown={(e) => {
		if (e.target === field) e.preventDefault();
	}}
>
	<!-- svelte-ignore a11y_click_events_have_key_events -->
	<div
		class="field"
		class:open
		class:in-use={inUse}
		bind:this={field}
		onclick={() => input.focus()}
	>
		<div class="chips">
			{#each inUse ? chosen : chosen.slice(0, 1) as r (r.slug)}
				<span class="chip m">
					{r.slug}
					<button
						type="button"
						class="x"
						aria-label="Remove {r.slug}"
						tabindex="-1"
						onmousedown={keepFocus}
						onclick={(e) => {
							e.stopPropagation();
							remove(r.slug);
						}}
					>
						<svg width="8" height="8" viewBox="0 0 8 8" aria-hidden="true">
							<path d="M1 1 7 7M7 1 1 7" stroke="currentColor" stroke-width="1.3"></path>
						</svg>
					</button>
				</span>
			{/each}
			{#if !inUse && chosen.length > 1}
				<span class="more m">+{chosen.length - 1}</span>
			{/if}
			<input
				bind:this={input}
				bind:value={text}
				class="m"
				class:empty={value.length === 0}
				class:idle={!inUse && value.length > 0}
				role="combobox"
				aria-label="Add a repository"
				aria-expanded={open}
				aria-controls="{id}-list"
				aria-activedescendant={open && rows[active] ? `${id}-${active}` : undefined}
				aria-autocomplete="list"
				placeholder={value.length === 0 ? placeholder : inUse ? 'Add…' : undefined}
				autocomplete="off"
				spellcheck="false"
				{onkeydown}
				{oninput}
				onclick={show}
			/>
		</div>
		<button
			type="button"
			class="toggle"
			aria-label="Choose repositories"
			aria-expanded={open}
			tabindex="-1"
			onmousedown={keepFocus}
			onclick={(e) => {
				e.stopPropagation();
				input.focus();
				if (open) close();
				else show();
			}}
		>
			<Chevron />
		</button>
	</div>

	{#if open}
		<div
			bind:this={menu}
			class="menu"
			class:up={placement?.up}
			role="dialog"
			aria-label="Choose repositories"
			style:width="{menuWidth}px"
			style:left="{shift}px"
			style:max-height={placement ? `${placement.maxHeight}px` : undefined}
		>
			<div
				class="rows"
				id="{id}-list"
				role="listbox"
				aria-multiselectable="true"
				aria-label="Repositories"
				{@attach containWheel}
			>
				{#if chosen.length > 0}
					<div class="sh">
						<span>Selected</span>
						<button type="button" class="btn clear" onclick={() => onchange([])}>Clear</button>
					</div>
				{/if}
				{#each rows as r, i (r.slug)}
					{@const on = i < chosen.length}
					{@const at = on || query === '' ? -1 : r.slug.toLowerCase().indexOf(query)}
					{#if i === chosen.length}
						<div class="sh" class:rule={chosen.length > 0}>
							{query !== '' ? `Matching “${text.trim()}”` : showAll ? 'All repositories' : 'Recent'}
						</div>
					{/if}
					<!-- svelte-ignore a11y_click_events_have_key_events -->
					<div
						id="{id}-{i}"
						class="row"
						class:active={i === active}
						role="option"
						aria-selected={on}
						tabindex="-1"
						onmousedown={keepFocus}
						onpointermove={() => (active = i)}
						onclick={() => toggle(r)}
					>
						<input type="checkbox" checked={on} tabindex="-1" aria-hidden="true" />
						<span class="m slug">
							{#if at < 0}{r.slug}{:else}{r.slug.slice(0, at)}<b>
									{r.slug.slice(at, at + query.length)}
								</b>{r.slug.slice(at + query.length)}{/if}
						</span>
						<span class="date">{dateOf(r)}</span>
					</div>
				{/each}
				{#if listed.length === 0}
					<div class="sh" class:rule={chosen.length > 0}>
						{query !== '' ? `Matching “${text.trim()}”` : 'Recent'}
					</div>
					<div class="none">
						{#if query !== ''}
							No {others.length === 0 ? 'other ' : ''}repository matches{activeOnly
								? ` with a run in ${activeDays} days`
								: ''}.
						{:else if others.length === 0}
							Every repository is chosen.
						{:else}
							No other repository has a run in {activeDays} days.
						{/if}
					</div>
				{/if}
			</div>
			<div class="foot">
				<button
					type="button"
					class="btn"
					disabled={everyListed}
					title={everyListed ? 'Every repository is listed' : undefined}
					onclick={() => {
						showAll = true;
						activeOnly = false;
						input.focus();
					}}
				>
					Show all repositories
				</button>
				<label class="recent">
					<input
						type="checkbox"
						checked={activeOnly}
						onchange={(e) => {
							activeOnly = e.currentTarget.checked;
							input.focus();
						}}
					/>
					Active in {activeDays} days
				</label>
			</div>
		</div>
	{/if}
</div>

<style>
	/* As wide as its chips while not in use; in use, as wide as the menu, the
	   chips wrapping inside. */
	.chooser {
		position: relative;
		width: fit-content;
		max-width: 100%;
	}
	.chooser.in-use {
		width: 340px;
	}
	.field {
		display: flex;
		align-items: center;
		gap: 4px;
		min-height: 28px;
		box-sizing: border-box;
		border: 1px solid #dadce0;
		border-radius: 4px;
		padding: 2px 4px 2px 8px;
		background: #ffffff;
		cursor: text;
	}
	.field.open,
	.field.in-use {
		border-color: #1967d2;
		box-shadow: 0 0 0 1px #1967d2;
	}
	.chips {
		display: flex;
		align-items: center;
		gap: 4px;
		flex: 1;
		min-width: 0;
		overflow: hidden;
	}
	.in-use .chips {
		flex-wrap: wrap;
	}
	.chip {
		display: inline-flex;
		align-items: center;
		gap: 2px;
		min-width: 0;
		background: #e8f0fe;
		color: #174ea6;
		border-radius: 4px;
		padding: 0 0 0 8px;
		font-size: 12px;
		white-space: nowrap;
	}
	.x {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 20px;
		height: 20px;
		border: 0;
		background: none;
		color: inherit;
		padding: 0;
		cursor: pointer;
	}
	.x:hover {
		color: #0b3a8c;
	}
	.more {
		font-size: 12px;
		color: #5f6368;
		padding: 0 2px;
		white-space: nowrap;
	}
	input.m {
		flex: 1 0 72px;
		width: 72px;
		min-width: 72px;
		border: 0;
		outline: none;
		padding: 2px 0;
		font-size: 12px;
		color: #202124;
		background: transparent;
	}
	input.empty {
		flex-basis: 120px;
	}
	/* Out of sight but in the tab order: the "+N" stands in for it. */
	input.idle {
		flex: 0 0 0;
		width: 0;
		min-width: 0;
	}
	/* The placeholder of an empty chooser reads as its value. */
	input.empty::placeholder {
		color: #202124;
		font-family: Geist, Arial, sans-serif;
	}
	input.m:focus::placeholder {
		color: #5f6368;
	}
	.toggle {
		display: inline-flex;
		flex: none;
		border: 0;
		background: none;
		color: #5f6368;
		padding: 6px;
		cursor: pointer;
	}
	.menu {
		position: absolute;
		top: calc(100% + 4px);
		z-index: 30;
		display: flex;
		flex-direction: column;
		box-sizing: border-box;
		background: #ffffff;
		border: 1px solid #dadce0;
		border-radius: 6px;
		box-shadow: 0 4px 12px rgba(60, 64, 67, 0.28);
		overflow: hidden;
	}
	.menu.up {
		top: auto;
		bottom: calc(100% + 4px);
	}
	.rows {
		overflow-y: auto;
		min-height: 0;
		padding-bottom: 4px;
	}
	.sh {
		display: flex;
		align-items: center;
		padding: 8px 12px 2px;
		font-size: 12px;
		font-weight: 500;
		color: #5f6368;
	}
	.sh.rule {
		border-top: 1px solid #f1f3f4;
		margin-top: 4px;
	}
	.clear {
		margin: -4px -6px -4px auto;
	}
	.row {
		display: grid;
		grid-template-columns: 16px minmax(0, 1fr) auto;
		gap: 8px;
		align-items: center;
		padding: 5px 12px;
		font-size: 12px;
		cursor: pointer;
	}
	.row.active {
		background: #f1f3f4;
	}
	.row input {
		margin: 0;
		pointer-events: none;
	}
	.slug b {
		font-weight: 600;
	}
	.slug {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.date {
		color: #5f6368;
	}
	.none {
		padding: 5px 12px;
		font-size: 12px;
		color: #5f6368;
	}
	.foot {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 4px;
		border-top: 1px solid #dadce0;
		padding: 6px 8px;
		font-size: 12px;
	}
	.foot .btn:disabled {
		color: #5f6368;
		cursor: default;
	}
	.recent {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		margin-left: auto;
		padding: 4px;
		color: #5f6368;
		cursor: pointer;
	}
	.recent input {
		margin: 0;
	}
	@media (pointer: coarse) {
		.x {
			width: 28px;
			height: 28px;
		}
		.row {
			padding-top: 10px;
			padding-bottom: 10px;
		}
		.toggle {
			padding: 10px;
		}
	}
</style>
