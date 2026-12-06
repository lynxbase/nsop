<!--
	The row under the header on every screen: kind chip, version picker,
	title, copy-link button and the page's actions on the right.

	<TitleRow kind="Release" title="Micro benchmarks" suffix={run.command} suffixMono>
		{#snippet picker()}<RunPicker size="title" ... />{/snippet}
		{#snippet actions()}<a class="btn" href="/">All releases</a>{/snippet}
	</TitleRow>
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import CopyButton from './CopyButton.svelte';

	interface Props {
		/** "Release", "Benchmark", "Compare", "Suite", "Query". */
		kind: string;
		/** The version picker, after the chip. */
		picker?: Snippet;
		/** Bold text before the title: "26.12.1.106 → 26.12.2.9", "JSONBench Q2". */
		subject?: string;
		/** The h1. */
		title: string;
		/** Sets the title in monospace, for a benchmark name. */
		mono?: boolean;
		/**
		 * Muted text after the title: a package, a command. As a list, pieces
		 * that each stay on one line, such as a flag and its value.
		 */
		suffix?: string | string[];
		/** Sets the suffix in 12 px monospace, for a command. */
		suffixMono?: boolean;
		/** Title of the suffix: the whole command when the suffix is cut short. */
		suffixTitle?: string;
		/** Text the copy button copies; the page URL when left out. */
		copyText?: string;
		/** Name of the copy button when it copies copyText: "Copy command". */
		copyLabel?: string;
		/** Links and buttons on the right: <a class="btn">. */
		actions?: Snippet;
	}

	let {
		kind,
		picker,
		subject,
		title,
		mono = false,
		suffix,
		suffixMono = false,
		suffixTitle,
		copyText,
		copyLabel,
		actions
	}: Props = $props();
</script>

<div class="row">
	<span class="chip kind">{kind}</span>
	{@render picker?.()}
	{#if subject}<span class="subject">{subject}</span>{/if}
	<!-- The h1 and the copy button touch, so the button stays on the line of the last word. -->
	<!-- prettier-ignore -->
	<div class="head"><h1>{#if mono}<span class="m title-m">{title}</span>{:else}{title}{/if}{#if suffix}{suffixMono ? ' · ' : ' '}<span class={suffixMono ? 'm suffix-m' : 'suffix'} title={suffixTitle}>{suffixMono ? '' : '· '}{#if typeof suffix === 'string'}{suffix}{:else}{#each suffix as part, i (i)}{i > 0 ? ' ' : ''}<span class={i < suffix.length - 1 ? 'part' : 'last'}>{part}</span>{/each}{/if}</span>{/if}</h1><CopyButton text={copyText} label={copyLabel} /></div>
	<div class="spacer"></div>
	{@render actions?.()}
</div>

<style>
	.row {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 8px 16px;
		border-bottom: 1px solid #dadce0;
		flex-wrap: wrap;
	}
	.kind {
		background: #f1f3f4;
		color: #202124;
		font-family: Geist, Arial, sans-serif;
		font-size: 12px;
		padding: 2px 8px;
	}
	/* The page title is the size of the section headings and set apart by
	   weight. */
	.subject {
		font-size: 14px;
		font-weight: 600;
	}
	.head {
		min-width: 0;
		white-space: nowrap;
	}
	h1 {
		display: inline;
		margin: 0;
		font-size: 14px;
		font-weight: 600;
		white-space: normal;
		overflow-wrap: anywhere;
	}
	/* Takes the height of a line of the title and centres on it. */
	.head > :global(.btn) {
		margin: -3px 0 -3px 12px;
		vertical-align: top;
	}
	/* A piece moves to the next line whole; only one wider than the line
	   breaks. The last is text that does not break, as an inline block would
	   let the copy button wrap alone. */
	.part {
		display: inline-block;
		max-width: 100%;
	}
	.last {
		white-space: nowrap;
	}
	.title-m {
		font-size: 14px;
	}
	.suffix-m {
		font-size: 12px;
		font-weight: 400;
		color: #5f6368;
	}
	.suffix {
		color: #5f6368;
		font-size: 12px;
		font-weight: 400;
	}
	@media (max-width: 600px) {
		.row {
			gap: 8px 12px;
		}
		.spacer {
			flex-basis: 100%;
			height: 0;
		}
	}
</style>
