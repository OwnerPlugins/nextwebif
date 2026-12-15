<script lang="ts">
	import { urls } from '#lib/api';
	import { hue, initials } from '#lib/util';

	let { ref, name = '', size = 44 }: { ref: string; name?: string; size?: number } = $props();

	// remember misses across components so we don't hammer the box
	const failed = (globalThis as any).__piconFailed ?? ((globalThis as any).__piconFailed = new Set<string>());
	let broken = $state(false);
	let key = $derived(ref + '|' + name);
	$effect(() => {
		broken = failed.has(key);
	});
</script>

<div class="picon" style="--s:{size}px; --h:{hue(name || ref)}">
	{#if !broken && ref}
		<img
			src={urls.picon(ref, name)}
			alt=""
			loading="lazy"
			onerror={() => {
				failed.add(key);
				broken = true;
			}}
		/>
	{:else}
		<span>{initials(name)}</span>
	{/if}
</div>

<style>
	.picon {
		width: calc(var(--s) * 1.6);
		height: var(--s);
		flex: none;
		border-radius: 9px;
		display: grid;
		place-items: center;
		background: hsl(var(--h) 22% 20%);
		
		overflow: hidden;
	}
	img {
		width: 100%;
		height: 100%;
		object-fit: contain;
		padding: 3px;
		background: rgba(255, 255, 255, 0.02);
	}
	span {
		font-weight: 750;
		font-size: calc(var(--s) * 0.32);
		letter-spacing: 0.02em;
		color: hsl(var(--h) 80% 86%);
		text-transform: uppercase;
	}
</style>
