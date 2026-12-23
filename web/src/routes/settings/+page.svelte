<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { onMount } from 'svelte';
	import { api } from '#lib/api';
	import { live, toast, toastError } from '#lib/state.svelte';
	import type { AppConfig, Setting } from '#lib/types';
	import { MonitorPlay, Link, ShieldCheck, SlidersHorizontal, Search, Save, TriangleAlert, Check, Cpu, Server, Container, Zap, Info, Package, Languages } from '@lucide/svelte';
	import Packages from './Packages.svelte';
	import Webif from './Webif.svelte';
	import Language from './Language.svelte';

	let tab = $state<'stream' | 'conn' | 'expert' | 'pkg' | 'lang' | 'about'>('stream');
	let cfg = $state<AppConfig | null>(null);
	let piconText = $state('');
	let newPassword = $state('');
	let saving = $state(false);

	onMount(async () => {
		try {
			cfg = await api.config();
			piconText = cfg.piconDirs.join('\n');
		} catch (e) {
			toastError(e);
		}
	});

	async function saveCfg() {
		if (!cfg) return;
		saving = true;
		try {
			cfg.piconDirs = piconText.split('\n').map((s) => s.trim()).filter(Boolean);
			cfg.password = newPassword;
			await api.saveConfig(cfg);
			newPassword = '';
			cfg = await api.config();
			live.app = await api.app();
			toast(T('Einstellungen gespeichert'), 'ok');
		} catch (e) {
			toastError(e);
		} finally {
			saving = false;
		}
	}

	async function removePassword() {
		if (!cfg) return;
		cfg.password = '-';
		await api.saveConfig(cfg).catch(toastError);
		cfg = await api.config();
		toast(T('Passwortschutz entfernt'), 'ok');
	}

	const modes = [
		{ id: 'direct', icon: Zap, title: 'Direkt', text: 'Der Stream der Box wird durchgereicht und im Browser umgepackt. Kaum CPU-Last. Ton in MP2/AC3 spielt nicht jeder Browser.' },
		{ id: 'ffmpeg', icon: Cpu, title: 'Ton umwandeln (ffmpeg auf der Box)', text: 'Bild wird kopiert, nur der Ton wird zu AAC. Funktioniert in jedem Browser. Benötigt das Paket ffmpeg auf dem Receiver.' },
		{ id: 'transcode', icon: Server, title: 'Hardware-Transcoding', text: 'Nutzt den Transcoding-Port der Box (meist 8002), sofern das Modell das unterstützt.' },
		{ id: 'external', icon: Container, title: 'Externer Dienst', text: 'Ein ffmpeg-Container (z. B. auf Proxmox/Docker) holt den Stream und wandelt ihn um.' }
	] as const;

	// ---------- expert ----------
	let settings = $state<Setting[]>([]);
	let sq = $state('');
	let edits = $state<Record<string, string>>({});
	let loadedExpert = false;
	$effect(() => {
		if (tab === 'expert' && !loadedExpert) {
			loadedExpert = true;
			api.settings().then((s) => (settings = s)).catch(toastError);
		}
	});
	let filtered = $derived(settings.filter((s) => !sq || s.key.toLowerCase().includes(sq.toLowerCase()) || s.value.toLowerCase().includes(sq.toLowerCase())));
	let grouped = $derived.by(() => {
		const g = new Map<string, Setting[]>();
		for (const s of filtered.slice(0, 600)) {
			const sec = s.key.split('.')[1] ?? 'other';
			if (!g.has(sec)) g.set(sec, []);
			g.get(sec)!.push(s);
		}
		return [...g.entries()];
	});
	const isBool = (v: string) => v === 'true' || v === 'false' || v === 'True' || v === 'False';

	async function saveSetting(s: Setting, value: string) {
		try {
			await api.setSetting(s.key, value);
			s.value = value;
			delete edits[s.key];
			toast(`${s.key} = ${value}`, 'ok', 2000);
		} catch (e) {
			toastError(e);
		}
	}

	async function reloadLists() {
		try {
			await api.bq.reload();
			toast(T('Senderlisten neu geladen'), 'ok');
		} catch (e) {
			toastError(e);
		}
	}
</script>

<div class="page">
	<div class="page-head">
		<div class="grow">
			<h1>{T('Einstellungen')}</h1>
			<p>{T('NextWebif und Receiver konfigurieren')}</p>
		</div>
	</div>

	<div class="layout">
		<nav class="tabs panel">
			<button class:on={tab === 'stream'} onclick={() => (tab = 'stream')}><MonitorPlay size={18} /> {T('Streaming')}</button>
			<button class:on={tab === 'conn'} onclick={() => (tab = 'conn')}><Link size={18} /> {T('Verbindung & Sicherheit')}</button>
			<button class:on={tab === 'expert'} onclick={() => (tab = 'expert')}><SlidersHorizontal size={18} /> {T('Receiver (Experte)')}</button>
			<button class:on={tab === 'pkg'} onclick={() => (tab = 'pkg')}><Package size={18} /> {T('Pakete')}</button>
			<button class:on={tab === 'lang'} onclick={() => (tab = 'lang')}><Languages size={18} /> {T('Sprache')}</button>
			<button class:on={tab === 'about'} onclick={() => (tab = 'about')}><Info size={18} /> {T('Über')}</button>
		</nav>

		<div class="content">
			{#if cfg && tab === 'stream'}
				<section class="panel sec">
					<h2>{T('Stream-Modus')}</h2>
					<p class="muted small">{T('Standard für Live-TV im Browser. Im Player lässt sich der Modus jederzeit umschalten.')}</p>
					<div class="modes">
						{#each modes as m}
							<button class="mode" class:on={cfg.stream.mode === m.id} onclick={() => cfg && (cfg.stream.mode = m.id)}>
								<div class="row"><m.icon size={18} /><b>{T(m.title)}</b>{#if cfg.stream.mode === m.id}<Check size={16} class="tick" />{/if}</div>
								<span class="small muted">{T(m.text)}</span>
								{#if m.id === 'ffmpeg'}
									<span class="chip {live.app?.ffmpeg ? 'ok' : 'warn'}" style="margin-top:6px">{live.app?.ffmpeg ? T('ffmpeg gefunden') : T('ffmpeg fehlt – opkg install ffmpeg')}</span>
								{/if}
							</button>
						{/each}
					</div>
				</section>
				<section class="panel sec">
					<h2>{T('Details')}</h2>
					<div class="form">
						<label class="field">{T('Stream-Port der Box')} <input class="input" type="number" bind:value={cfg.stream.port} /></label>
						<label class="field">{T('Transcoding-Port')} <input class="input" type="number" bind:value={cfg.stream.transcodePort} /></label>
						<label class="field">{T('ffmpeg-Pfad')} <input class="input mono" bind:value={cfg.stream.ffmpegPath} /></label>
						<label class="field">{T('Audio-Bitrate (AAC)')} <input class="input" bind:value={cfg.stream.audioBitrate} /></label>
						<label class="field span">{T('Externer Dienst – URL-Vorlage')}
							<input class="input mono" bind:value={cfg.stream.externalUrl} />
							<span class="tiny dim"><code>{'{url}'}</code> {T('= Stream-URL der Box,')} <code>{'{ref}'}</code> {T('= Service-Referenz. Ein passendes Docker-Setup liegt im Projekt unter')} <code>{T('docker/')}</code>.</span>
						</label>
						<label class="field span">{T('Öffentlicher Hostname für VLC-Playlists')}
							<input class="input" placeholder={T('leer = Adresse aus dem Browser')} bind:value={cfg.stream.publicHost} />
						</label>
					</div>
					<div class="row foot"><span class="spacer"></span><button class="btn primary" disabled={saving} onclick={saveCfg}><Save size={16} /> {T('Speichern')}</button></div>
				</section>
			{:else if cfg && tab === 'conn'}
				<Webif />
				<section class="panel sec">
					<h2>{T('Verbindung zu enigma2')}</h2>
					<p class="muted small">{T('Aktiv:')} <b>{live.app?.adapter === 'bridge' ? T('NextWebif-Bridge (direkt in enigma2)') : live.app?.adapter === 'openwebif' ? 'OpenWebif' : live.app?.adapter}</b></p>
					<div class="seg" style="margin:6px 0 4px">
						<button class:on={cfg.backend === 'auto'} onclick={() => cfg && (cfg.backend = 'auto')}>{T('Automatisch')}</button>
						<button class:on={cfg.backend === 'bridge'} onclick={() => cfg && (cfg.backend = 'bridge')}>{T('Nur Bridge')}</button>
						<button class:on={cfg.backend === 'openwebif'} onclick={() => cfg && (cfg.backend = 'openwebif')}>{T('Nur OpenWebif')}</button>
					</div>
					<p class="tiny dim">{T('„Automatisch“ nutzt die eingebaute Bridge und weicht auf OpenWebif aus, falls sie nicht läuft oder etwas nicht unterstützt. Wirkt nach einem Neustart von NextWebif.')}</p>
					<p class="muted small" style="margin-top:14px">{T('OpenWebif (nur als Ausweichlösung nötig): Läuft NextWebif auf der Box, bleibt hier')} <code>{T('http://127.0.0.1')}</code>{T('. Änderungen gelten nach einem Neustart von NextWebif.')}</p>
					<div class="form">
						<label class="field span">{T('OpenWebif-Adresse')} <input class="input mono" bind:value={cfg.openwebifUrl} /></label>
						<label class="field">{T('Benutzer')} <input class="input" autocomplete="off" bind:value={cfg.openwebifUser} /></label>
						<label class="field">{T('Passwort')} <input class="input" type="password" autocomplete="new-password" placeholder={T('unverändert')} bind:value={cfg.openwebifPassword} /></label>
						<label class="field">{T('Einstellungsordner')} <input class="input mono" bind:value={cfg.settingsDir} /></label>
						<label class="field">{T('Backup-Ordner')} <input class="input mono" bind:value={cfg.backupDir} /></label>
						<label class="field span">{T('Picon-Ordner (einer pro Zeile)')} <textarea class="input mono" rows="4" bind:value={piconText}></textarea></label>
						<label class="row small span"><span class="switch"><input type="checkbox" bind:checked={cfg.autoReload} /><span></span></span> {T('Senderlisten nach dem Speichern automatisch auf dem Receiver neu laden')}</label>
					</div>
				</section>
				<section class="panel sec">
					<h2><ShieldCheck size={18} /> {T('Zugriffsschutz')}</h2>
					<p class="muted small">{cfg.passwordSet ? T('Die Oberfläche ist mit einem Passwort geschützt.') : T('Ohne Passwort kann jeder im Heimnetz die Box steuern.')}</p>
					<div class="row wrap">
						<input class="input" type="password" autocomplete="new-password" placeholder={cfg.passwordSet ? T('Neues Passwort') : T('Passwort festlegen')} bind:value={newPassword} />
						{#if cfg.passwordSet}<button class="btn danger" onclick={removePassword}>{T('Schutz entfernen')}</button>{/if}
					</div>
					<div class="row foot"><span class="spacer"></span><button class="btn primary" disabled={saving} onclick={saveCfg}><Save size={16} /> {T('Speichern')}</button></div>
				</section>
			{:else if tab === 'expert'}
				<section class="panel sec">
					<div class="warn row"><TriangleAlert size={18} /><span class="small">{T('Direkter Zugriff auf alle enigma2-Einstellungen (')}<code>{T('config.*')}</code>{T('). Falsche Werte können den Receiver beeinträchtigen. Änderungen werden sofort gespeichert.')}</span></div>
					<div class="search" style="margin:14px 0">
						<Search size={16} />
						<input class="input" placeholder={T('Einstellung suchen, z. B. hdmi, timeshift, epg, Nims …')} bind:value={sq} />
					</div>
					<div class="tiny dim">{filtered.length} {T('von')} {settings.length} {T('Einstellungen')}{filtered.length > 600 ? T(' – Suche eingrenzen, um alle zu sehen') : ''}</div>
					{#each grouped as [sec, items]}
						<h3 class="group">{sec}</h3>
						<div class="settings">
							{#each items as s (s.key)}
								<div class="setting">
									<div class="grow key mono ellipsis" title={s.key}>{s.key.split('.').slice(2).join('.') || s.key}</div>
									{#if isBool(s.value)}
										<label class="switch"><input type="checkbox" checked={s.value.toLowerCase() === 'true'} onchange={(e) => saveSetting(s, (e.target as HTMLInputElement).checked ? 'true' : 'false')} /><span></span></label>
									{:else}
										<input class="input sm mono val" value={edits[s.key] ?? s.value} oninput={(e) => (edits[s.key] = (e.target as HTMLInputElement).value)} onkeydown={(e) => e.key === 'Enter' && saveSetting(s, edits[s.key] ?? s.value)} />
										<button class="btn sm icon" class:primary={edits[s.key] !== undefined && edits[s.key] !== s.value} disabled={edits[s.key] === undefined || edits[s.key] === s.value} onclick={() => saveSetting(s, edits[s.key])} title={T('Übernehmen')}><Check size={15} /></button>
									{/if}
								</div>
							{/each}
						</div>
					{/each}
				</section>
			{:else if tab === 'pkg'}
				<Packages />
			{:else if tab === 'lang'}
				<Language />
			{:else if tab === 'about'}
				<section class="panel sec">
					<h2>NextWebif {live.app?.version}</h2>
					<p class="muted">{T('Moderne Weboberfläche für enigma2-Receiver. Adapter:')} <b>{live.app?.adapter}</b>{live.app?.mock ? T(' (Demo-Modus mit simuliertem Receiver)') : ''}.</p>
					<div class="row wrap">
						<button class="btn" onclick={reloadLists}>{T('Senderlisten neu laden')}</button>
						<button class="btn" onclick={() => api.power(3).then(() => toast(T('GUI wird neu gestartet'), 'ok')).catch(toastError)}>{T('enigma2-GUI neu starten')}</button>
					</div>
				</section>
			{/if}
		</div>
	</div>
</div>

<style>
	.layout {
		display: grid;
		grid-template-columns: 260px 1fr;
		gap: 18px;
		align-items: start;
	}
	.tabs {
		display: flex;
		flex-direction: column;
		padding: 8px;
		gap: 2px;
		position: sticky;
		top: 24px;
	}
	.tabs button {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 11px 12px;
		border: 0;
		border-radius: 11px;
		background: none;
		color: var(--text-2);
		font: inherit;
		font-weight: 550;
		text-align: left;
		cursor: pointer;
	}
	.tabs button:hover {
		background: rgba(120, 120, 128, 0.13);
	}
	.tabs button.on {
		background: var(--accent-soft);
		color: white;
	}
	.content {
		display: flex;
		flex-direction: column;
		gap: 18px;
		min-width: 0;
	}
	.sec {
		padding: 22px;
	}
	.sec h2 {
		display: flex;
		align-items: center;
		gap: 8px;
		margin-bottom: 4px;
	}
	.modes {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
		gap: 12px;
		margin-top: 14px;
	}
	.mode {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 6px;
		padding: 16px;
		border-radius: 14px;
		border: 1px solid var(--line-2);
		background: rgba(0, 0, 0, 0.4);
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
		transition: border-color 0.15s, background 0.15s;
	}
	.mode:hover {
		border-color: rgba(120, 120, 128, 0.4);
	}
	.mode.on {
		border-color: rgba(10, 132, 255, 0.7);
		background: var(--accent-soft);
		box-shadow: 0 0 0 3px rgba(10, 132, 255, 0.12);
	}
	.mode :global(.tick) {
		color: var(--accent);
		margin-left: auto;
	}
	.form {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 14px;
		margin-top: 16px;
	}
	.span {
		grid-column: 1 / -1;
	}
	.foot {
		margin-top: 18px;
	}
	code {
		font-size: 0.85em;
		padding: 1px 5px;
		border-radius: 5px;
		background: rgba(120, 120, 128, 0.26);
	}
	.warn {
		padding: 12px 14px;
		border-radius: 12px;
		background: rgba(255, 159, 10, 0.08);
		border: 1px solid rgba(255, 159, 10, 0.25);
		color: #fde68a;
		align-items: flex-start;
	}
	.group {
		margin: 22px 0 8px;
		font-size: 0.75rem;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--accent);
	}
	.settings {
		display: flex;
		flex-direction: column;
		border: 1px solid var(--line);
		border-radius: 12px;
		overflow: hidden;
	}
	.setting {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 7px 10px;
		min-height: 46px;
	}
	.setting + .setting {
		border-top: 1px solid var(--line);
	}
	.setting:hover {
		background: rgba(120, 120, 128, 0.078);
	}
	.key {
		color: var(--text-2);
	}
	.val {
		width: min(320px, 45%);
		height: 32px;
	}
	@media (max-width: 860px) {
		.layout {
			grid-template-columns: 1fr;
		}
		.tabs {
			position: static;
			flex-direction: row;
			overflow-x: auto;
		}
		.tabs button {
			white-space: nowrap;
		}
		.form {
			grid-template-columns: 1fr;
		}
	}
</style>
