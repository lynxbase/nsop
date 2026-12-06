<!--
	The grey bordered monospace block. command: one wrapped line with a copy
	button ("Run locally"); output: go test output, scrolling sideways; query:
	query text in a system's language.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import CopyButton from './CopyButton.svelte';

	interface Props {
		/** The text shown and copied. */
		text?: string;
		variant?: 'command' | 'output' | 'query';
		/** Shows a copy button; on by default for a command. */
		copy?: boolean;
		/** Name of the copy button. */
		copyLabel?: string;
		/** Rich content in place of text (highlighted output); copy still copies text. */
		children?: Snippet;
	}

	let {
		text = '',
		variant = 'output',
		copy,
		copyLabel = 'Copy command',
		children
	}: Props = $props();

	const showCopy = $derived(copy ?? variant === 'command');
</script>

{#if variant === 'command'}
	<div class="command">
		<code class="m">
			{#if children}{@render children()}{:else}{text}{/if}
		</code>
		{#if showCopy}<CopyButton {text} label={copyLabel} style="padding: 0" />{/if}
	</div>
{:else}
	<div class="wrap">
		<pre class="m {variant}">{#if children}{@render children()}{:else}{text}{/if}</pre>
		{#if showCopy}<span class="corner"><CopyButton {text} label={copyLabel} /></span>{/if}
	</div>
{/if}

<style>
	.command {
		display: flex;
		align-items: flex-start;
		gap: 6px;
		background: #f8f9fa;
		border: 1px solid #dadce0;
		border-radius: 4px;
		padding: 8px 10px;
	}
	code {
		font-size: 12px;
		line-height: 16px;
		flex: 1;
		word-break: break-all;
	}
	.wrap {
		position: relative;
	}
	pre {
		margin: 0;
		background: #f8f9fa;
		border: 1px solid #dadce0;
		border-radius: 4px;
		font-size: 12px;
		overflow-x: auto;
	}
	.output {
		padding: 12px 16px;
		line-height: 17px;
	}
	/* Query texts wrap: suites keep many on one line. The right padding keeps them clear of the copy button. */
	.query {
		padding: 12px 36px 12px 12px;
		line-height: 18px;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	.corner {
		position: absolute;
		top: 4px;
		right: 4px;
	}
</style>
