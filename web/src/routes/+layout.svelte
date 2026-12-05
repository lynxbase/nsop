<script lang="ts">
	import '@fontsource/geist/400.css';
	import '@fontsource/geist/500.css';
	import '@fontsource/geist/600.css';
	import '@fontsource/geist-mono/400.css';
	import '@fontsource/geist-mono/500.css';
	import '../app.css';
	import Header from '#lib/shell/Header.svelte';
	import LoadingBar from '#lib/ui/LoadingBar.svelte';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();
</script>

<LoadingBar />
<div class="app">
	<Header />
	<main>
		{@render children()}
	</main>
</div>
