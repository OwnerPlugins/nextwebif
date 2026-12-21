<script lang="ts">
	import { onMount } from 'svelte';
	import { api, urls } from '#lib/api';
	import { clock, live, play, toast, toastError, webuiUrl } from '#lib/state.svelte';
	import type { DeviceInfo, EpgEvent, Timer, Tuner } from '#lib/types';
	import { fmtMinutes, fmtRelDay, fmtTime, progress, remaining } from '#lib/util';
	import Picon from '#lib/components/Picon.svelte';
	import Modal from '#lib/components/Modal.svelte';
	import EventSheet from '#lib/components/EventSheet.svelte';
	import { goto } from '$app/navigation';
	import {
		MonitorPlay, Gamepad2, CircleDot, RefreshCw, Cpu, HardDrive, Satellite, AlarmClock, Power, RotateCcw,
		MessageSquare, Moon, PowerOff, Network, ArrowRight, AppWindow, ExternalLink
	} from '@lucide/svelte';

	let info = $state<DeviceInfo | null>(null);
	let upcoming = $state<EpgEvent[]>([]);
	let timers = $state<Timer[]>([]);
	let shot = $state('');
	let shotLoading = $state(false);
	let msgOpen = $state(false);
	let msgText = $state('');
	let sel = $state<EpgEvent | null>(null);
	let confirmPower = $state<{ state: number; label: string } | null>(null);

	let st = $derived(live.status);
	let sig = $derived(live.signal);

	let lastRef = '';
	$effect(() => {
		const ref = st?.serviceRef;
		if (ref && ref !== lastRef) {
			lastRef = ref;
			api.epgService(ref).then((e) => (upcoming = e.filter((x) => x.begin + x.duration > clock.now).slice(0, 4))).catch(() => {});
			refreshShot();
		}
	});

	function refreshShot() {
		shotLoading = true;
		const img = new Image();
		const u = urls.screenshot('all', 960);
		img.onload = () => {
			shot = u;
			shotLoading = false;
		};
		img.onerror = () => (shotLoading = false);
		img.src = u;
	}

	// ---- tuners (refreshed while the page is open) ----
	let tuners = $state<Tuner[]>([]);
	let busy = $derived(tuners.map((t, i) => [t, i] as const).filter(([t]) => t.live || t.rec || t.stream));
	let liveTuner = $derived(busy.find(([t]) => t.live));
	const letter = (t: Tuner, i: number) => t.name.replace(/^Tuner\s*/i, '') || String.fromCharCode(65 + i);
	const shortType = (type: string) => {
		const m = type.match(/DVB-[A-Z0-9]+/i);
		return (m ? m[0].toUpperCase() : type) + (/FBC/i.test(type) ? ' FBC' : '');
	};
	function loadTuners() {
		api.tuners().then((t) => (tuners = t)).catch(() => {});
	}
	let tunerKey = '';
	$effect(() => {
		// refresh right after zapping / recording changes
		const k = `${live.status?.serviceRef}|${live.status?.recording}|${live.status?.standby}`;
		if (k !== tunerKey) {
			tunerKey = k;
			setTimeout(loadTuners, 800);
		}
	});

	onMount(() => {
		loadTuners();
		const tv = setInterval(() => document.visibilityState === 'visible' && loadTuners(), 10000);
		api.info().then((i) => (info = i)).catch(toastError);
		api.timers().then((t) => (timers = t.filter((x) => x.end > Date.now() / 1000 && x.state < 3).slice(0, 5))).catch(() => {});
		const iv = setInterval(() => document.visibilityState === 'visible' && refreshShot(), 15000);
		return () => {
			clearInterval(iv);
			clearInterval(tv);
		};
	});

	function watch() {
		if (!st) return;
		play(st.serviceRef, st.serviceName);
		goto('/tv');
	}

	async function recordNow() {
		if (!st?.event) return;
		try {
			await api.timerAdd({ serviceRef: st.serviceRef, eventId: st.event.id });
			toast(`Aufnahme gestartet: ${st.event.title}`, 'ok');
		} catch (e) {
			toastError(e);
		}
	}

	async function power(state: number, label: string) {
		confirmPower = null;
		try {
			await api.power(state);
			toast(label, 'ok');
		} catch (e) {
			toastError(e);
		}
	}

	async function sendMsg() {
		try {
			await api.message(msgText, 1, 15);
			toast('Nachricht auf dem TV angezeigt', 'ok');
			msgOpen = false;
			msgText = '';
		} catch (e) {
			toastError(e);
		}
	}

	const gauge = (v: number) => `conic-gradient(var(--c) ${v * 3.6}deg, rgba(120, 120, 128, 0.26) 0)`;
</script>

<div class="page">
	<div class="page-head">
		<div>
			<h1>Übersicht</h1>
			<p>{info ? `${info.brand} ${info.model}` : 'Receiver'} · {info?.image ?? ''}</p>
		</div>
	</div>

	<div class="grid">
		<!-- NOW -->
		<section class="panel hero">
			<div class="shot" style={shot ? `background-image:url('${shot}')` : ''}>
				<div class="shade"></div>
				<button class="btn sm ghost refresh" onclick={refreshShot} title="Screenshot aktualisieren">
					<RefreshCw size={15} class={shotLoading ? 'spin' : ''} />
				</button>
				{#if st}
					<div class="hero-body">
						<div class="row">
							<Picon ref={st.serviceRef} name={st.serviceName} size={42} />
							<div>
								<div class="row" style="gap:8px">
									<b class="chan">{st.serviceName}</b>
									{#if st.recording}<span class="chip rec"><span class="dot rec"></span> REC</span>{/if}
									{#if st.standby}<span class="chip">Standby</span>{/if}
								</div>
								{#if st.event}<div class="small muted">{fmtTime(st.event.begin)} – {fmtTime(st.event.begin + st.event.duration)} · {remaining(st.event, clock.now)}</div>{/if}
							</div>
						</div>
						<h2 class="event">{st.event?.title ?? 'Keine EPG-Daten'}</h2>
						{#if st.event?.short}<p class="muted desc">{st.event.short}</p>{/if}
						{#if st.event}<div class="bar"><i style="width:{progress(st.event, clock.now) * 100}%"></i></div>{/if}
						<div class="row wrap" style="margin-top:16px">
							<button class="btn primary" onclick={watch}><MonitorPlay size={17} /> Im Browser ansehen</button>
							<a class="btn" href="/remote"><Gamepad2 size={17} /> Fernbedienung</a>
							{#if st.event}<button class="btn" onclick={recordNow}><CircleDot size={17} color="var(--rec)" /> Aufnehmen</button>{/if}
						</div>
					</div>
				{/if}
			</div>
			{#if upcoming.length > 1}
				<div class="next">
					{#each upcoming.slice(1) as e}
						<button class="next-item" onclick={() => (sel = e)}>
							<span class="small dim">{fmtTime(e.begin)}</span>
							<span class="ellipsis">{e.title}</span>
						</button>
					{/each}
				</div>
			{/if}
		</section>

		<!-- SIGNAL -->
		<section class="panel card">
			<div class="card-head"><Satellite size={18} /><h3>Empfang</h3>{#if liveTuner}<span class="chip ok" title={liveTuner[0].type}>Tuner {letter(liveTuner[0], liveTuner[1])}</span>{/if}<span class="spacer"></span><span class="tiny dim">{sig?.db ?? ''}</span></div>
			<div class="gauges">
				{#each [{ l: 'SNR', v: sig?.snr ?? 0, c: '#64d2ff' }, { l: 'AGC', v: sig?.agc ?? 0, c: '#30d158' }] as g}
					<div class="gauge" style="--c:{g.c}; background:{gauge(g.v)}">
						<div><b>{g.v}<small>%</small></b><span class="tiny dim">{g.l}</span></div>
					</div>
				{/each}
				<div class="ber">
					<span class="tiny dim">BER</span>
					<b class:bad={(sig?.ber ?? 0) > 0}>{sig?.ber ?? 0}</b>
					<span class="tiny {(sig?.snr ?? 0) > 60 ? 'chip ok' : 'chip warn'}">{(sig?.snr ?? 0) > 60 ? 'Sehr gut' : 'Schwach'}</span>
				</div>
			</div>
		</section>

		<!-- TIMERS -->
		<section class="panel card">
			<div class="card-head"><AlarmClock size={18} /><h3>Nächste Timer</h3><span class="spacer"></span><a href="/timers" class="btn ghost sm">Alle <ArrowRight size={14} /></a></div>
			{#if timers.length === 0}
				<div class="dim small" style="padding:10px 0">Keine Timer geplant.</div>
			{:else}
				<div class="list">
					{#each timers as t}
						<div class="li">
							<Picon ref={t.serviceRef} name={t.serviceName} size={26} />
							<div class="grow">
								<div class="ellipsis small"><b>{t.name}</b></div>
								<div class="tiny dim">{fmtRelDay(t.begin)} · {fmtTime(t.begin)} · {t.serviceName}</div>
							</div>
							{#if t.state === 2}<span class="chip rec">läuft</span>{:else if t.justplay}<span class="chip">Zap</span>{/if}
						</div>
					{/each}
				</div>
			{/if}
		</section>

		<!-- SYSTEM -->
		<section class="panel card">
			<div class="card-head"><Cpu size={18} /><h3>System</h3></div>
			{#if info}
				<dl>
					<dt>Modell</dt><dd>{info.brand} {info.model}</dd>
					<dt>Image</dt><dd>{info.image}</dd>
					<dt>Chipsatz</dt><dd>{info.chipset || '–'}</dd>
					<dt>Kernel</dt><dd>{info.kernel}</dd>
					<dt>Laufzeit</dt><dd>{info.uptime}</dd>
					{#each info.ifaces ?? [] as i}<dt>{i.name}</dt><dd class="mono">{i.ip}</dd>{/each}
				</dl>
			{/if}
		</section>

		<!-- TUNERS -->
		<section class="panel card">
			<div class="card-head"><Network size={18} /><h3>Tuner</h3><span class="spacer"></span><span class="tiny dim">{busy.length} von {tuners.length} belegt</span></div>
			<div class="tuners">
				{#each tuners as t, i}
					<div class="tuner" class:live={!!t.live} class:rec={!!t.rec} class:stream={!!t.stream && !t.live && !t.rec} title="{t.name} · {t.type}">
						<b>{letter(t, i)}</b>
						<span class="tiny ellipsis">{shortType(t.type)}</span>
					</div>
				{/each}
			</div>
			{#if busy.length}
				<div class="busy">
					{#each busy as [t, i]}
						{#if t.live}<div class="use"><span class="tl live">{letter(t, i)}</span><span class="kind">Live</span><span class="ellipsis">{t.live}</span></div>{/if}
						{#if t.rec}<div class="use"><span class="tl rec">{letter(t, i)}</span><span class="kind">Aufnahme</span><span class="ellipsis">{t.rec}</span></div>{/if}
						{#if t.stream}<div class="use"><span class="tl stream">{letter(t, i)}</span><span class="kind">Stream</span><span class="ellipsis">{t.stream}</span></div>{/if}
					{/each}
				</div>
			{:else if tuners.length}
				<div class="small dim" style="margin-top:12px">Alle Tuner frei</div>
			{/if}
		</section>

		<!-- STORAGE -->
		<section class="panel card">
			<div class="card-head"><HardDrive size={18} /><h3>Speicher</h3></div>
			{#each info?.disks ?? [] as d}
				{@const cap = parseFloat(d.capacity)}
				{@const free = parseFloat(d.free)}
				<div class="disk">
					<div class="row small"><b>{d.mount}</b><span class="dim ellipsis">{d.model}</span><span class="spacer"></span><span class="muted">{d.free} frei</span></div>
					<div class="bar" style="height:6px;margin-top:6px"><i style="width:{cap ? (1 - free / cap) * 100 : 0}%"></i></div>
				</div>
			{:else}
				<div class="dim small">Kein Datenträger gefunden.</div>
			{/each}
		</section>

		{#if live.webuis.length}
			<!-- OTHER WEB INTERFACES ON THE BOX -->
			<section class="panel card">
				<div class="card-head"><AppWindow size={18} /><h3>Weboberflächen</h3></div>
				<div class="links">
					{#each live.webuis as u (u.id)}
						<a class="link" href={webuiUrl(u)} target="_blank" rel="noopener">
							<b class="ellipsis">{u.name}</b>
							<span class="small dim">{u.scheme === 'https' ? 'HTTPS · ' : ''}Port {u.port}</span>
							<ExternalLink size={15} class="dim" />
						</a>
					{/each}
				</div>
			</section>
		{/if}

		<!-- POWER -->
		<section class="panel card actions">
			<div class="card-head"><Power size={18} /><h3>Aktionen</h3></div>
			<div class="act-grid">
				<button class="btn" onclick={() => power(0, 'Standby umgeschaltet')}><Moon size={17} /> Standby</button>
				<button class="btn" onclick={() => (confirmPower = { state: 3, label: 'GUI wird neu gestartet' })}><RotateCcw size={17} /> GUI-Neustart</button>
				<button class="btn" onclick={() => (confirmPower = { state: 2, label: 'Receiver startet neu' })}><RefreshCw size={17} /> Neustart</button>
				<button class="btn danger" onclick={() => (confirmPower = { state: 1, label: 'Receiver fährt herunter' })}><PowerOff size={17} /> Ausschalten</button>
				<button class="btn" style="grid-column: 1 / -1" onclick={() => (msgOpen = true)}><MessageSquare size={17} /> Nachricht auf TV senden</button>
			</div>
		</section>
	</div>
</div>

<EventSheet bind:event={sel} />

<Modal bind:open={msgOpen} title="Nachricht an den TV">
	<textarea class="input" rows="4" style="width:100%" placeholder="z. B. Essen ist fertig! 🍽" bind:value={msgText}></textarea>
	{#snippet footer()}
		<button class="btn" onclick={() => (msgOpen = false)}>Abbrechen</button>
		<button class="btn primary" disabled={!msgText.trim()} onclick={sendMsg}>Senden</button>
	{/snippet}
</Modal>

<Modal bind:open={() => !!confirmPower, (v) => { if (!v) confirmPower = null; }} title="Bist du sicher?" width={420}>
	<p class="muted" style="margin:0">{confirmPower?.label}. Laufende Aufnahmen werden dabei unterbrochen.</p>
	{#snippet footer()}
		<button class="btn" onclick={() => (confirmPower = null)}>Abbrechen</button>
		<button class="btn danger" onclick={() => confirmPower && power(confirmPower.state, confirmPower.label)}>Ausführen</button>
	{/snippet}
</Modal>

<style>
	.grid {
		display: grid;
		grid-template-columns: repeat(12, 1fr);
		gap: 18px;
	}
	.hero {
		grid-column: span 8;
		grid-row: span 2;
		overflow: hidden;
		display: flex;
		flex-direction: column;
	}
	.card {
		grid-column: span 4;
		padding: 18px;
	}
	.actions {
		grid-column: span 4;
	}
	.card-head {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 14px;
		color: var(--text-2);
	}
	.card-head h3 {
		color: var(--text);
	}
	.shot {
		position: relative;
		flex: 1;
		min-height: 360px;
		background: #111 center/cover no-repeat;
		display: flex;
		align-items: flex-end;
	}
	.shade {
		position: absolute;
		inset: 0;
		background: linear-gradient(180deg, rgba(0, 0, 0, 0) 30%, rgba(0, 0, 0, 0.55) 62%, #1c1c1e 100%);
	}
	.refresh {
		position: absolute;
		top: 12px;
		right: 12px;
		background: rgba(0, 0, 0, 0.5);
		backdrop-filter: blur(8px);
	}
	.refresh :global(.spin) {
		animation: spin 1s linear infinite;
	}
	@keyframes spin {
		to {
			rotate: 360deg;
		}
	}
	.hero-body {
		position: relative;
		padding: 26px;
		width: 100%;
	}
	.chan {
		font-size: 1.05rem;
	}
	.event {
		font-size: clamp(1.5rem, 3vw, 2.3rem);
		margin-top: 16px;
		line-height: 1.1;
	}
	.desc {
		margin: 8px 0 14px;
		max-width: 640px;
	}
	.next {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		border-top: 1px solid var(--line);
	}
	.next-item {
		display: flex;
		flex-direction: column;
		gap: 2px;
		padding: 14px 18px;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
		min-width: 0;
	}
	.next-item + .next-item {
		border-left: 1px solid var(--line);
	}
	.next-item:hover {
		background: rgba(120, 120, 128, 0.13);
	}
	.gauges {
		display: flex;
		align-items: center;
		gap: 18px;
	}
	.gauge {
		width: 92px;
		height: 92px;
		border-radius: 50%;
		display: grid;
		place-items: center;
		transition: background 0.6s;
	}
	.gauge > div {
		width: 76px;
		height: 76px;
		border-radius: 50%;
		background: var(--panel-solid);
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
	}
	.gauge b {
		font-size: 1.35rem;
	}
	.gauge small {
		font-size: 0.7rem;
		color: var(--text-3);
	}
	.ber {
		display: flex;
		flex-direction: column;
		gap: 4px;
		align-items: flex-start;
	}
	.ber b {
		font-size: 1.3rem;
	}
	.ber b.bad {
		color: var(--warn);
	}
	.list {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.li {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	dl {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 7px 16px;
		margin: 0;
		font-size: 0.88rem;
	}
	dt {
		color: var(--text-3);
	}
	dd {
		margin: 0;
		text-align: right;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.tuners {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 8px;
	}
	.tuner {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 1px;
		padding: 8px 4px;
		border-radius: 10px;
		background: var(--fill-4);
		color: var(--text-3);
		min-width: 0;
		transition: background 0.3s;
	}
	.tuner b {
		font-size: 17px;
		font-family: var(--font-rounded);
		color: var(--text-2);
	}
	.tuner span {
		max-width: 100%;
		font-size: 10px;
	}
	.tuner.live {
		background: rgba(48, 209, 88, 0.16);
		color: var(--ok);
	}
	.tuner.live b {
		color: var(--ok);
	}
	.tuner.rec {
		background: rgba(255, 69, 58, 0.18);
		color: var(--rec);
	}
	.tuner.rec b {
		color: var(--rec);
	}
	.tuner.stream {
		background: var(--accent-soft);
		color: var(--accent-text);
	}
	.tuner.stream b {
		color: var(--accent-text);
	}
	.busy {
		display: flex;
		flex-direction: column;
		gap: 8px;
		margin-top: 14px;
	}
	.use {
		display: flex;
		align-items: center;
		gap: 8px;
		font-size: 13.5px;
		min-width: 0;
	}
	.tl {
		flex: none;
		width: 22px;
		height: 22px;
		border-radius: 6px;
		display: grid;
		place-items: center;
		font-weight: 700;
		font-size: 12px;
		color: #fff;
	}
	.tl.live {
		background: var(--ok);
		color: #000;
	}
	.tl.rec {
		background: var(--rec);
	}
	.tl.stream {
		background: var(--accent);
	}
	.kind {
		flex: none;
		color: var(--text-2);
		width: 64px;
	}
	.disk + .disk {
		margin-top: 14px;
	}
	.act-grid {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 8px;
	}
	@media (max-width: 1280px) {
		.hero {
			grid-column: span 12;
			grid-row: auto;
		}
		.card,
		.actions {
			grid-column: span 6;
		}
	}
	@media (max-width: 760px) {
		.card,
		.actions {
			grid-column: span 12;
		}
		.shot {
			min-height: 300px;
		}
		.hero-body {
			padding: 18px;
		}
		.next {
			grid-template-columns: 1fr;
		}
		.next-item + .next-item {
			border-left: 0;
			border-top: 1px solid var(--line);
		}
	}
	.links {
		display: flex;
		flex-direction: column;
		gap: 2px;
		margin-top: 6px;
	}
	.link {
		display: grid;
		grid-template-columns: 1fr auto auto;
		align-items: center;
		gap: 10px;
		padding: 10px 8px;
		border-radius: 10px;
		color: inherit;
		text-decoration: none;
	}
	.link:hover {
		background: var(--fill);
	}
</style>
