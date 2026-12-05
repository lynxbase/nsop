<!--
	Copies text, or the current page URL when no text is given, and confirms
	for a moment. Without children it is the grey copy icon of the title rows
	and code boxes; with children it is a text button ("Copy link").
-->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';

	interface Props extends Omit<HTMLButtonAttributes, 'children'> {
		/** What to copy; the page URL when left out. A function is called on click. */
		text?: string | (() => string);
		/** Accessible name of the icon button. */
		label?: string;
		children?: Snippet;
	}

	let { text, label = 'Copy link to this page', children, ...rest }: Props = $props();

	let copied = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;

	async function copy() {
		const value = typeof text === 'function' ? text() : (text ?? location.href);
		await writeClipboard(value);
		copied = true;
		clearTimeout(timer);
		timer = setTimeout(() => (copied = false), 1500);
	}

	// navigator.clipboard needs a secure context; nsop served over plain HTTP
	// on a LAN address falls back to the older selection command.
	async function writeClipboard(value: string) {
		if (navigator.clipboard && window.isSecureContext) {
			await navigator.clipboard.writeText(value);
			return;
		}
		const area = document.createElement('textarea');
		area.value = value;
		area.style.position = 'fixed';
		area.style.opacity = '0';
		document.body.append(area);
		area.select();
		document.execCommand('copy');
		area.remove();
	}
</script>

{#if children}
	<button type="button" class="btn" {...rest} onclick={copy}>
		<span class="swap">
			<span class:hidden={copied}>{@render children()}</span>
			<span class:hidden={!copied} aria-hidden={!copied}>Copied</span>
		</span>
	</button>
{:else}
	<button
		type="button"
		class="btn icon"
		class:done={copied}
		aria-label={label}
		title={copied ? 'Copied' : label}
		{...rest}
		onclick={copy}
	>
		{#if copied}
			<svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
				<path d="M2 6.5 4.8 9.2 10 3" fill="none" stroke="currentColor" stroke-width="1.5"></path>
			</svg>
		{:else}
			<svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
				<rect x="3.5" y="3.5" width="7" height="7" rx="1" fill="none" stroke="currentColor"
				></rect><path d="M2 8.5V2.5a1 1 0 0 1 1-1h5.5" fill="none" stroke="currentColor"></path>
			</svg>
		{/if}
		<span class="sr" aria-live="polite">{copied ? 'Copied' : ''}</span>
	</button>
{/if}

<style>
	.icon {
		position: relative;
		color: #5f6368;
	}
	.icon.done {
		color: #137333;
	}
	/* Both labels take the same cell, so confirming does not move the row. */
	.swap {
		display: inline-grid;
	}
	.swap > span {
		grid-area: 1 / 1;
	}
	.hidden {
		visibility: hidden;
	}
	.sr {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
