<!--
	One search result: the name with its matches bold over a muted detail
	line, and the figure on the right. A link, so middle click and cmd-click
	open it in a new tab. In the header panel it is an option of the results
	listbox: out of the tab order, tinted while active.
-->
<script lang="ts">
	import ExternalIcon from '#lib/ui/ExternalIcon.svelte';
	import { segments } from './highlight.ts';
	import type { Row } from './rows.ts';

	interface Props {
		row: Row;
		/** Element id, for aria-activedescendant. */
		id?: string;
		/** Renders the row as an option of a listbox. */
		option?: boolean;
		active?: boolean;
		/** Left and right padding in px: 14 in the panel, 16 on the page. */
		inset?: number;
		onpointermove?: () => void;
		onclick?: (e: MouseEvent) => void;
	}

	let {
		row,
		id,
		option = false,
		active = false,
		inset = 14,
		onpointermove,
		onclick
	}: Props = $props();
</script>

{#snippet body()}
	<span class="main">
		<span class="m name">
			{#each segments(row.name, row.matches) as s, i (i)}{#if s.bold}<b>
						{s.text}
					</b>{:else}{s.text}{/if}{/each}
		</span><br /><span class="detail">{row.detail}</span>
	</span>
	<span class="side">
		{#if row.value}<span class="m value">{row.value}</span>{/if}{#if row.change}{' · '}<span
				class={row.change.tone}
			>
				{row.change.text}
			</span>{/if}{#if row.aside}{row.aside}{/if}{#if row.github}GitHub <ExternalIcon />{/if}
	</span>
{/snippet}

{#if row.href}
	<a
		{id}
		class="blk row"
		class:on={active}
		class:page={!option}
		style:padding-inline="{inset}px"
		href={row.href}
		target={row.external ? '_blank' : undefined}
		rel={row.external ? 'noopener noreferrer' : undefined}
		role={option ? 'option' : undefined}
		aria-selected={option ? active : undefined}
		tabindex={option ? -1 : undefined}
		{onpointermove}
		{onclick}
	>
		{@render body()}
	</a>
{:else}
	<div
		{id}
		class="row"
		class:on={active}
		style:padding-inline="{inset}px"
		role={option ? 'option' : undefined}
		aria-selected={option ? active : undefined}
		aria-disabled={option ? true : undefined}
		{onpointermove}
	>
		{@render body()}
	</div>
{/if}

<style>
	.row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 12px;
		align-items: center;
		padding-block: 6px;
		text-decoration: none;
		color: #202124;
	}
	a.row:hover {
		color: #202124;
	}
	.row.on {
		background: #e8f0fe;
	}
	.row.page:hover {
		background: #f8f9fa;
	}
	/* Two inline 12 px lines split by <br>, as in the mockup: each line box
	   keeps the 13 px strut of the row, which sets the row's height. */
	.main {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.name {
		font-size: 12px;
	}
	b {
		font-weight: 600;
		color: inherit;
	}
	.detail {
		font-size: 12px;
		color: #5f6368;
	}
	.side {
		font-size: 12px;
		color: #5f6368;
		text-align: right;
		white-space: nowrap;
	}
	.value {
		color: #202124;
	}
	.good {
		color: #137333;
	}
	.bad {
		color: #b3261e;
	}
	@media (max-width: 600px) {
		.row {
			grid-template-columns: minmax(0, 1fr);
			gap: 2px;
		}
		.side {
			text-align: left;
		}
	}
</style>
