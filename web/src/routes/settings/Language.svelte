<script lang="ts">
	import { T, LANGS, i18n, setLanguage } from '#lib/i18n/index.svelte';
	import { api } from '#lib/api';
	import { live, toast, toastError } from '#lib/state.svelte';
	import { Languages, Check } from '@lucide/svelte';

	let busy = $state(false);

	async function pick(code: string) {
		if (busy || code === i18n.setting) return;
		busy = true;
		try {
			await api.setLanguage(code);
			if (live.app) live.app.language = code;
			await setLanguage(code);
			toast(T('Sprache geändert'), 'ok');
		} catch (e) {
			toastError(e);
		} finally {
			busy = false;
		}
	}

	const options = $derived([{ code: 'auto', name: T('Automatisch (Sprache des Browsers)') }, ...LANGS]);
</script>

<section class="panel sec">
	<h2><Languages size={18} /> {T('Sprache')} <span class="dim small">· Language</span></h2>
	<p class="muted small">{T('Gilt für alle Geräte, die NextWebif öffnen. „Automatisch“ nimmt die Sprache des jeweiligen Browsers.')}</p>
	<div class="langs">
		{#each options as o (o.code)}
			<button class="lang" class:on={i18n.setting === o.code} disabled={busy} onclick={() => pick(o.code)}>
				<span class="grow">{o.name}</span>
				{#if i18n.setting === o.code}<Check size={16} />{/if}
			</button>
		{/each}
	</div>
	<p class="tiny dim">{T('Übersetzungen ins Englische, Türkische, Niederländische, Französische, Italienische, Spanische und Polnische wurden maschinell erstellt. Verbesserungen gerne auf GitHub.')}</p>
</section>

<style>
	h2 {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.langs {
		margin: 14px 0 10px;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
		gap: 8px;
	}
	.lang {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 11px 14px;
		border-radius: 12px;
		border: 1px solid var(--line);
		background: var(--panel-2);
		color: inherit;
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.lang.on {
		border-color: var(--accent);
		background: rgba(10, 132, 255, 0.12);
	}
</style>
