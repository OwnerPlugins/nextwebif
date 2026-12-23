<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { onDestroy, onMount } from 'svelte';
	import { api } from '#lib/api';
	import { live, toast, toastError } from '#lib/state.svelte';
	import type { WebifStatus } from '#lib/types';
	import { Globe, CircleCheck, LoaderCircle, CircleMinus } from '@lucide/svelte';

	let st = $state<WebifStatus | null>(null);
	let busy = $state(false);
	let t: ReturnType<typeof setTimeout> | undefined;

	onMount(load);
	onDestroy(() => clearTimeout(t));

	async function load() {
		clearTimeout(t);
		try {
			st = await api.webif.get();
		} catch {
			/* ignore */
		}
		// keep watching while the port is not taken yet (GUI restart)
		if (st?.enabled && !st.listening) t = setTimeout(load, 3000);
	}

	async function toggle(on: boolean) {
		if (!st) return;
		if (on && st.openwebifInstalled && st.openwebifPort === st.port) {
			const okay = confirm(T('OpenWebif wird auf Port 8088 verlegt und die Oberfläche der Box startet neu. NextWebif übernimmt danach Port {port}. Fortfahren?', { port: st.port }));
			if (!okay) return;
		}
		busy = true;
		try {
			const r = await api.webif.set(on);
			toast(r.message, 'ok', 6000);
		} catch (e) {
			toastError(e);
		} finally {
			busy = false;
			load();
		}
	}

	const host = $derived(typeof location !== 'undefined' ? location.hostname : 'box');
</script>

<section class="panel sec">
	<h2><Globe size={18} /> {T('Statt OpenWebif nutzen')}</h2>
	<p class="muted small">
		{T('Apps wie vuplusTV, Kodi (Enigma2-Client), dreamDroid oder IPTV-Player sprechen mit dem Webinterface auf Port 80. NextWebif beantwortet deren Anfragen selbst, OpenWebif wird dafür nicht mehr gebraucht. Die Streams kommen weiter direkt vom Stream-Server der Box (Port 8001).')}
	</p>

	{#if st}
		<div class="row opt">
			<label class="switch"><input type="checkbox" checked={st.enabled} disabled={busy} onchange={(e) => toggle((e.target as HTMLInputElement).checked)} aria-label={T('NextWebif auf Port 80')} /><span></span></label>
			<span>{T('NextWebif auf Port')} {st.port} {T('als Webinterface der Box')}</span>
		</div>

		<div class="status small">
			{#if st.enabled && st.listening}
				<CircleCheck size={16} color="var(--ok)" /> <span>{T('Aktiv: Apps und Browser erreichen NextWebif unter')} <b class="mono">{T('http://')}{host}{st.port === 80 ? '' : ':' + st.port}</b></span>
			{:else if st.enabled}
				<LoaderCircle size={16} class="spin" /> <span>{T('Wartet, bis Port')} {st.port} {T('frei ist')}{st.openwebifInstalled ? T(' (Neustart der Oberfläche läuft) …') : ' …'}</span>
			{:else}
				<CircleMinus size={16} color="var(--text-3)" /> <span>{T('Aus – NextWebif läuft nur auf seinem eigenen Port.')}</span>
			{/if}
		</div>
		{#if st.openwebifInstalled}
			<p class="tiny dim">{T('OpenWebif ist installiert und läuft auf Port')} {st.openwebifPort}{st.openwebifPort !== st.port ? T(' – erreichbar unter http://') + host + ':' + st.openwebifPort : ''}.</p>
		{/if}
		<p class="tiny dim">
			{#if live.app?.authRequired}
				{T('Anmeldung in Apps: Benutzer')} <code>{T('root')}</code> {T('(beliebig) und dein NextWebif-Passwort.')}
			{:else}
				{T('Ohne NextWebif-Passwort ist die App-Schnittstelle offen, so wie OpenWebif im Heimnetz.')}
			{/if}
			{T('NextWebif bleibt zusätzlich auf seinem eigenen Port erreichbar, falls etwas schiefgeht.')}
		</p>

		{#if st.unknown?.length}
			<h3 class="group">{T('Anfragen, die NextWebif noch nicht kennt')}</h3>
			<p class="tiny dim">{T('Wenn eine App etwas nicht kann, steht hier, wonach sie gefragt hat. Gerne als Issue auf GitHub melden.')}</p>
			<div class="unknown mono small">
				{#each st.unknown as u}<div>{u.endpoint}</div>{/each}
			</div>
		{/if}
	{:else}
		<p class="small muted">{T('Lädt …')}</p>
	{/if}
</section>

<style>
	h2 {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.opt {
		gap: 10px;
		margin-top: 12px;
	}
	.status {
		display: flex;
		align-items: center;
		gap: 8px;
		margin-top: 12px;
		padding: 10px 12px;
		border-radius: 10px;
		background: var(--fill);
	}
	.group {
		margin: 18px 0 4px;
	}
	.unknown {
		margin-top: 8px;
		padding: 8px 12px;
		border-radius: 10px;
		background: var(--fill);
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	:global(.spin) {
		animation: wspin 0.9s linear infinite;
	}
	@keyframes wspin {
		to {
			transform: rotate(360deg);
		}
	}
</style>
