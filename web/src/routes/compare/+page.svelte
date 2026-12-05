<script lang="ts">
	import { page } from '$app/state';
	import { param, withParams } from '#lib/url.ts';
	import CopyButton from '#lib/ui/CopyButton.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';

	const base = $derived(param.string(page.url, 'base'));
	const head = $derived(param.string(page.url, 'head'));
	const metric = $derived(param.string(page.url, 'metric', 'sec/op'));
</script>

<svelte:head><title>Compare · nsop</title></svelte:head>

<TitleRow
	kind="Compare"
	subject={base && head ? `${base} → ${head}` : undefined}
	title="Micro benchmarks, benchstat"
>
	{#snippet actions()}
		<a class="btn" href={withParams(page.url, { base: head, head: base })}>Swap versions</a>
		<CopyButton>Copy link</CopyButton>
	{/snippet}
</TitleRow>
<Tabs
	param="metric"
	active={metric}
	tabs={[
		{ key: 'sec/op', label: 'sec/op' },
		{ key: 'B/op', label: 'B/op' },
		{ key: 'allocs/op', label: 'allocs/op' },
		{ key: 'B/s', label: 'B/s' }
	]}
/>
<EmptyState title="The comparison is not built yet">
	It will compare any two runs benchmark by benchmark, as benchstat does.
</EmptyState>
