<!--
	A row of .tg toggles with one choice on ("All / Releases / Nightly",
	"sec/op / MB/s / B/op"). With param, the toggles are links that set that
	query parameter and keep the others, the default option (the first unless
	defaultValue names another) leaving it out; with onchange, they are buttons.
	An option with disabled stays focusable, does nothing and says why in its title.
-->
<script lang="ts">
	import { page } from '$app/state';
	import { withParams } from '#lib/url.ts';

	interface Option {
		value: string;
		label: string;
		count?: number | string | null;
		/** Shown on hover and read as the option's description: "3 runs". */
		title?: string;
		href?: string;
		/** Why the option cannot be picked; the option is then shown disabled. */
		disabled?: string;
		/** With href: keeps scroll position and focus, as the param links do, for a view of the same page. */
		keep?: boolean;
	}

	interface Props {
		options: Option[];
		value: string;
		/** Accessible name of the group: "Show", "Scale". */
		label: string;
		/** Renders links that set this query parameter. */
		param?: string;
		/** The option the URL leaves out; the first option when not given. */
		defaultValue?: string;
		/** Renders buttons that call this. */
		onchange?: (value: string) => void;
		/** The tighter toggles of the search panel (2 px vertical padding). */
		small?: boolean;
		/** Wrap onto more lines instead of staying in one inline group. */
		wrap?: boolean;
	}

	let {
		options,
		value,
		label,
		param,
		defaultValue,
		onchange,
		small = false,
		wrap = false
	}: Props = $props();

	function href(o: Option): string {
		return (
			o.href ??
			withParams(page.url, {
				[param!]: o.value === (defaultValue ?? options[0].value) ? null : o.value
			})
		);
	}
</script>

<span class="group" class:wrap role="group" aria-label={label}>
	{#each options as o (o.value)}
		{@const on = o.value === value}
		{#if o.disabled}
			<button type="button" class="tg off" class:small aria-disabled="true" title={o.disabled}>
				{o.label}{#if o.count !== undefined && o.count !== null}{' '}{o.count}{/if}
			</button>
		{:else if param || o.href}
			<a
				class="tg"
				class:on
				class:small
				href={href(o)}
				title={o.title}
				aria-current={on ? 'true' : undefined}
				data-sveltekit-reset={o.href && !o.keep ? undefined : 'false'}
			>
				{o.label}{#if o.count !== undefined && o.count !== null}{' '}{o.count}{/if}
			</a>
		{:else}
			<button
				type="button"
				class="tg"
				class:on
				class:small
				title={o.title}
				aria-pressed={on}
				onclick={() => onchange?.(o.value)}
			>
				{o.label}{#if o.count !== undefined && o.count !== null}{' '}{o.count}{/if}
			</button>
		{/if}
	{/each}
</span>

<style>
	.group {
		display: inline-flex;
		gap: 4px;
	}
	.group.wrap {
		display: flex;
		flex-wrap: wrap;
	}
	.small {
		padding: 2px 8px;
	}
	.off,
	.off:hover {
		color: #9aa0a6;
		border-color: #e8eaed;
		cursor: not-allowed;
	}
	.off:active {
		transform: none;
	}
	@media (pointer: coarse) {
		.small {
			padding: 6px 8px;
		}
	}
</style>
