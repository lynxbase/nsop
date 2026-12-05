<script lang="ts">
	import SuiteScreen from '#lib/systems/SuiteScreen.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<SuiteScreen suite={data.suite} />
