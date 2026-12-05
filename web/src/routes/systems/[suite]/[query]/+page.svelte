<script lang="ts">
	import QueryScreen from '#lib/systems/QueryScreen.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<QueryScreen suite={data.suite} query={data.query} />
