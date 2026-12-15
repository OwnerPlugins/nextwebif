<script lang="ts">
	import { toasts } from '#lib/state.svelte';
	import { CircleCheck, CircleAlert, Info } from '@lucide/svelte';
	import { fly } from 'svelte/transition';
</script>

<div class="toasts">
	{#each toasts as t (t.id)}
		<div class="toast {t.kind}" transition:fly={{ y: 16, duration: 200 }}>
			{#if t.kind === 'ok'}<CircleCheck size={18} />{:else if t.kind === 'error'}<CircleAlert size={18} />{:else}<Info size={18} />{/if}
			<span>{t.text}</span>
		</div>
	{/each}
</div>

<style>
	.toasts {
		position: fixed;
		right: 20px;
		bottom: calc(var(--nowbar) + 24px);
		z-index: 200;
		display: flex;
		flex-direction: column;
		gap: 8px;
		align-items: flex-end;
		pointer-events: none;
	}
	.toast {
		display: flex;
		align-items: center;
		gap: 10px;
		max-width: 420px;
		padding: 11px 15px;
		border-radius: 13px;
		background: rgba(28, 28, 30, 0.95);
		border: 1px solid var(--line-2);
		box-shadow: 0 16px 40px -12px rgba(0, 0, 0, 0.8);
		font-size: 0.88rem;
		backdrop-filter: blur(12px);
	}
	.ok :global(svg) {
		color: var(--ok);
	}
	.error {
		border-color: rgba(255, 69, 58, 0.45);
	}
	.error :global(svg) {
		color: var(--danger);
	}
	.info :global(svg) {
		color: var(--accent-2);
	}
	@media (max-width: 860px) {
		.toasts {
			left: 12px;
			right: 12px;
			bottom: calc(var(--nowbar) + 84px);
			align-items: stretch;
		}
	}
</style>
