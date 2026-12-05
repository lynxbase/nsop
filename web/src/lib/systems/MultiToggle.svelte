<!--
	A row of .tg toggles that picks any number of options, with "All" first.
	Each toggle is a link that sets a comma-separated query parameter and
	keeps the others; All, or every option picked, leaves it out.
-->
<script lang="ts">
	import { page } from '$app/state';
	import { withParams } from '#lib/url.ts';

	interface Props {
		options: { value: string; label: string }[];
		/** Picked values; empty for All. */
		value: string[];
		/** Accessible name of the group: "System". */
		label: string;
		param: string;
	}

	let { options, value, label, param }: Props = $props();

	function href(v: string | null): string {
		let next: string[] = [];
		if (v !== null) {
			next = value.includes(v) ? value.filter((x) => x !== v) : [...value, v];
			// Keep the URL in option order, and drop it when it says All.
			next = options.map((o) => o.value).filter((x) => next.includes(x));
			if (next.length === options.length) next = [];
		}
		return withParams(page.url, { [param]: next });
	}
</script>

<span class="group" role="group" aria-label={label}>
	<a
		class="tg"
		class:on={value.length === 0}
		href={href(null)}
		aria-current={value.length === 0 ? 'true' : undefined}
		data-sveltekit-reset="false"
	>
		All
	</a>
	{#each options as o (o.value)}
		{@const on = value.includes(o.value)}
		<a
			class="tg"
			class:on
			href={href(o.value)}
			aria-current={on ? 'true' : undefined}
			data-sveltekit-reset="false"
		>
			{o.label}
		</a>
	{/each}
</span>

<style>
	.group {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
	}
</style>
