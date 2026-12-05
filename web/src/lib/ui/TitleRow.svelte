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
		/** Muted text after the title: a package, a command. */
		suffix?: string;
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
	<h1>
		{#if mono}<span class="m title-m">
				{title}
			</span>{:else}{title}{/if}{#if suffix && suffixMono}{' · '}<span
				class="m suffix-m"
				title={suffixTitle}
			>
				{suffix}
			</span>{:else if suffix}{' '}<span class="suffix" title={suffixTitle}>· {suffix}</span>{/if}
	</h1>
	<CopyButton text={copyText} label={copyLabel} />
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
	.subject {
		font-size: 14px;
		font-weight: 500;
	}
	h1 {
		margin: 0;
		font-size: 14px;
		font-weight: 400;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.title-m {
		font-size: 14px;
	}
	.suffix-m {
		font-size: 12px;
		color: #5f6368;
	}
	.suffix {
		color: #5f6368;
		font-size: 12px;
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
