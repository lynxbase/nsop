<!--
	The Machine cell, the last column of the Releases table, on one line: the
	machine as a person names it, then its CPUs and memory. The rest of its
	environment is in the title, and in a visually hidden list for screen
	readers.
-->
<script lang="ts">
	import type { EnvironmentInfo } from '#lib/api/types.ts';
	import { machineDetails, machineName, machineSize } from './machine.ts';

	interface Props {
		/** The environment of the newest run of the run's environment; undefined while unknown. */
		env: EnvironmentInfo | undefined;
		environmentId: string;
	}

	let { env, environmentId }: Props = $props();

	const details = $derived(env ? machineDetails(env) : []);
	const size = $derived(env ? machineSize(env) : '');
</script>

{#if env}
	<td class="l machine" title={details.map(([t, v]) => `${t}: ${v}`).join('\n')}>
		<span class="line">
			<span class="name">{machineName(env)}</span>
			{#if size}<span class="muted size">· {size}</span>{/if}
		</span>
		<dl class="sr">
			{#each details as [t, v] (t)}<dt>{t}</dt>
				<dd>{v}</dd>{/each}
		</dl>
	</td>
{:else}
	<td class="l machine muted">{environmentId}</td>
{/if}

<style>
	/* The last column: it takes the room the others leave and never widens
	   the table; on one line, the name truncates and the CPUs and memory stay. */
	.machine {
		position: relative; /* holds the hidden list, which would widen the page */
		max-width: 0;
		font-family: Geist, Arial, sans-serif;
	}
	/* No taller than the other cells, so that rows keep their height. */
	.line {
		display: flex;
		gap: 4px;
		line-height: 16px;
		white-space: nowrap;
	}
	.name {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.size {
		flex: none;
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
