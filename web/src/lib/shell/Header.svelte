<!--
	The dark bar on every page: logo, sections, search, GitHub. On narrow
	screens the logo, sections and GitHub stay on the first line and the
	search field takes the whole second line.
-->
<script lang="ts">
	import { page } from '$app/state';
	import { findRepository } from '#lib/repos.ts';
	import { compareUrl, param, releasesUrl, sectionOf, systemsUrl } from '#lib/url.ts';
	import ExternalIcon from '#lib/ui/ExternalIcon.svelte';
	import Logo from './Logo.svelte';
	import SearchBox from './SearchBox.svelte';

	const section = $derived(sectionOf(page.url.pathname));
	const sections = [
		{ key: 'releases', label: 'Releases', href: releasesUrl() },
		{ key: 'compare', label: 'Compare', href: compareUrl({}) },
		{ key: 'systems', label: 'Systems', href: systemsUrl() }
	] as const;

	// The repository of the page: the only one of the store, else the one a
	// run-scoped page or Compare names in repo, or the one Releases shows
	// alone. Pages that span repositories have none.
	const repoUrl = $derived.by(() => {
		const repos = page.data.repositories ?? [];
		if (repos.length === 1) return repos[0].url;
		const id = page.route.id ?? '';
		const chosen = param.list(page.url, 'repo');
		if (id === '/' ? chosen.length !== 1 : !id.startsWith('/r/') && id !== '/compare') return '';
		return findRepository(repos, chosen[0] ?? '')?.url ?? '';
	});
</script>

<header>
	<a class="home" href={releasesUrl()} aria-label="nsop home">
		<Logo />
		<span class="m word">nsop</span>
	</a>
	<nav aria-label="Sections">
		{#each sections as s (s.key)}
			<a
				href={s.href}
				class:on={section === s.key}
				aria-current={section === s.key ? 'page' : undefined}
			>
				{s.label}
			</a>
		{/each}
		<a class="ext" href="https://github.com/lynxbase/nsop#readme">
			Docs <ExternalIcon />
		</a>
	</nav>
	<div class="gap"></div>
	<SearchBox />
	{#if repoUrl}<a class="gh" href={repoUrl}>GitHub</a>{/if}
</header>

<style>
	header {
		position: relative;
		z-index: 20;
		background: #36486f;
		color: #ffffff;
		height: 36px;
		display: flex;
		align-items: center;
		gap: 24px;
		padding: 0 16px;
	}
	.home {
		color: #ffffff;
		text-decoration: none;
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.word {
		font-size: 15px;
		font-weight: 500;
	}
	nav {
		display: flex;
		gap: 20px;
		font-size: 12px;
	}
	nav a {
		color: #d3dbea;
		padding: 9px 2px 7px;
		text-decoration: none;
		border-bottom: 2px solid transparent;
	}
	nav a:hover {
		color: #ffffff;
	}
	nav a.on {
		color: #ffffff;
		border-bottom-color: #ffffff;
		font-weight: 500;
	}
	nav a.ext {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		border-bottom: 0;
	}
	.gap {
		flex: 1 1 120px;
	}
	.gh {
		color: #ffffff;
		font-size: 12px;
	}
	.gh:hover,
	.home:hover {
		color: #ffffff;
	}

	@media (max-width: 760px) {
		header {
			height: auto;
			flex-wrap: wrap;
			gap: 0 12px;
			padding: 0 12px 8px;
		}
		nav {
			gap: 12px;
		}
		.gap {
			display: none;
		}
		.gh {
			margin-left: auto;
		}
		header > :global(.search) {
			order: 1;
			flex-basis: 100%;
		}
	}
	/* Below 400 px the word mark leaves no room for GitHub on the first line. */
	@media (max-width: 400px) {
		.word {
			display: none;
		}
	}
</style>
