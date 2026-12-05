<!--
	The page tab bar ("All benchmarks 142 / Changed 32", "Overview / CPU
	profile"). Each tab is a link that sets one query parameter and keeps the
	others; the first tab is the default and leaves the parameter out. A tab
	with its own href links there instead (suites, sibling queries).
-->
<script lang="ts">
	import { page } from '$app/state';
	import { withParams } from '#lib/url.ts';

	interface Tab {
		key: string;
		label: string;
		count?: number | string | null;
		href?: string;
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

	function href(t: Tab): string {
		return t.href ?? withParams(page.url, { [param]: t.key === tabs[0].key ? null : t.key });
	}
</script>

<nav aria-label={label}>
	{#each tabs as t (t.key)}
		<a
			href={href(t)}
			class:on={t.key === active}
			aria-current={t.key === active ? 'page' : undefined}
			data-sveltekit-reset={t.href ? undefined : 'false'}
		>
			{t.label}{#if t.count !== undefined && t.count !== null}{' '}<span class="m count">
					{t.count}
				</span>{/if}
		</a>
	{/each}
</nav>

<style>
	nav {
		display: flex;
		gap: 4px;
		padding: 0 16px;
		border-bottom: 1px solid #dadce0;
		background: #f8f9fa;
		flex-wrap: wrap;
	}
	a {
		padding: 10px 20px 8px;
		font-size: 13px;
		text-decoration: none;
		color: #5f6368;
		border-bottom: 2px solid transparent;
		white-space: nowrap;
	}
	a:hover {
		color: #202124;
	}
	a.on {
		color: #202124;
		border-bottom-color: #1967d2;
		font-weight: 500;
	}
	.count {
		font-size: 12px;
		color: #5f6368;
		font-weight: 400;
	}
	/* On phones the tabs stay on one line and scroll inside the bar. */
	@media (max-width: 600px) {
		nav {
			flex-wrap: nowrap;
			overflow-x: auto;
			scrollbar-width: none;
			padding: 0 4px;
		}
		a {
			padding: 12px 12px 10px;
		}
	}
</style>
