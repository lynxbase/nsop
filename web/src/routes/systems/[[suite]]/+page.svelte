<script lang="ts">
	import { page } from '$app/state';
	import { systemsUrl } from '#lib/url.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import { suiteLabel, suites } from '../suites';

	const suite = $derived(page.params.suite ?? suites[0].key);
</script>

<svelte:head><title>{suiteLabel(suite)} · nsop</title></svelte:head>

<TitleRow kind="Suite" subject={suiteLabel(suite)} title="Whole-database results" />
<Tabs
	label="Suite"
	active={suite}
	tabs={suites.map((s) => ({ key: s.key, label: s.label, href: systemsUrl(s.key) }))}
/>
<EmptyState title="The suite page is not built yet">
	It will rank LynxDB against other databases on this suite, query by query.
</EmptyState>
