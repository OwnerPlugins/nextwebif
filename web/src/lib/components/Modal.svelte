<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import type { Snippet } from 'svelte';
	import { X } from '@lucide/svelte';
	import { fade, fly } from 'svelte/transition';

	let {
		open = $bindable(false),
		title = '',
		width = 520,
		children,
		footer
	}: { open: boolean; title?: string; width?: number; children: Snippet; footer?: Snippet } = $props();

	function onkey(e: KeyboardEvent) {
		if (open && e.key === 'Escape') open = false;
	}
</script>

<svelte:window onkeydown={onkey} />

{#if open}
	<div class="backdrop" transition:fade={{ duration: 150 }} onclick={() => (open = false)} role="presentation"></div>
	<div class="modal panel" style="--w:{width}px" role="dialog" aria-modal="true" transition:fly={{ y: 24, duration: 220 }}>
		<header>
			<h2>{title}</h2>
			<button class="btn ghost icon sm" onclick={() => (open = false)} aria-label={T('Schließen')}><X size={18} /></button>
		</header>
		<div class="body">{@render children()}</div>
		{#if footer}<footer>{@render footer()}</footer>{/if}
	</div>
{/if}

<style>
	.backdrop {
		position: fixed;
		inset: 0;
		background: rgba(0, 0, 0, 0.6);
		backdrop-filter: blur(2px);
		z-index: 150;
	}
	.modal {
		position: fixed;
		z-index: 151;
		left: 50%;
		top: 50%;
		translate: -50% -50%;
		width: min(var(--w), calc(100vw - 24px));
		max-height: calc(100dvh - 48px);
		display: flex;
		flex-direction: column;
		background: rgba(28, 28, 30, 0.97);
	}
	header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 18px 18px 8px 22px;
	}
	.body {
		padding: 8px 22px 20px;
		overflow: auto;
	}
	footer {
		display: flex;
		justify-content: flex-end;
		gap: 10px;
		padding: 14px 22px 18px;
		border-top: 1px solid var(--line);
	}
</style>
