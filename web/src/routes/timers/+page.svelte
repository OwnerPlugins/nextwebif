<script lang="ts">
	import { T, locale } from '#lib/i18n/index.svelte';
	import { onMount } from 'svelte';
	import { api } from '#lib/api';
	import { clock, toast, toastError } from '#lib/state.svelte';
	import type { Bouquet, Service, Timer } from '#lib/types';
	import { fmtMinutes, fmtRelDay, fmtTime } from '#lib/util';
	import Picon from '#lib/components/Picon.svelte';
	import Modal from '#lib/components/Modal.svelte';
	import { Plus, Trash2, Pause, Play, CircleDot, Repeat, BellRing, AlarmClock } from '@lucide/svelte';

	let timers = $state<Timer[]>([]);
	let loading = $state(true);
	let show = $state<'upcoming' | 'done'>('upcoming');
	let del = $state<Timer | null>(null);

	// new timer form
	let open = $state(false);
	let bouquets = $state<Bouquet[]>([]);
	let bref = $state('');
	let services = $state<Service[]>([]);
	let f = $state({ serviceRef: '', name: '', description: '', date: '', start: '20:15', end: '22:00', justplay: false, days: [] as number[] });

	async function load() {
		loading = true;
		try {
			timers = await api.timers();
		} catch (e) {
			toastError(e);
		} finally {
			loading = false;
		}
	}
	onMount(load);

	let list = $derived(
		timers
			.filter((t) => (show === 'upcoming' ? t.state < 3 && t.end > clock.now : t.state === 3 || t.end <= clock.now))
			.sort((a, b) => (show === 'upcoming' ? a.begin - b.begin : b.begin - a.begin))
	);
	let groups = $derived.by(() => {
		const g: { day: string; items: Timer[] }[] = [];
		for (const t of list) {
			const d = fmtRelDay(t.begin);
			if (!g.length || g[g.length - 1].day !== d) g.push({ day: d, items: [] });
			g[g.length - 1].items.push(t);
		}
		return g;
	});

	async function toggle(t: Timer) {
		try {
			await api.timerToggle(t);
			await load();
		} catch (e) {
			toastError(e);
		}
	}
	async function remove() {
		if (!del) return;
		const t = del;
		del = null;
		try {
			await api.timerDelete(t);
			toast(T('Timer gelöscht'), 'ok');
			await load();
		} catch (e) {
			toastError(e);
		}
	}

	async function openNew() {
		open = true;
		const d = new Date();
		f.date = d.toISOString().slice(0, 10);
		if (!bouquets.length) {
			bouquets = await api.bouquets();
			bref = bouquets[0]?.ref ?? '';
		}
	}
	$effect(() => {
		if (bref) api.services(bref).then((s) => {
			services = s.filter((x) => !x.marker);
			if (!services.find((x) => x.ref === f.serviceRef)) f.serviceRef = services[0]?.ref ?? '';
		});
	});

	async function create() {
		const begin = Math.floor(new Date(`${f.date}T${f.start}`).getTime() / 1000);
		let end = Math.floor(new Date(`${f.date}T${f.end}`).getTime() / 1000);
		if (end <= begin) end += 86400;
		const repeated = f.days.reduce((a, d) => a | (1 << d), 0);
		try {
			await api.timerAdd({
				serviceRef: f.serviceRef, name: f.name || services.find((s) => s.ref === f.serviceRef)?.name || T('Timer'),
				description: f.description, begin, end, justplay: f.justplay, repeated
			});
			toast(T('Timer angelegt'), 'ok');
			open = false;
			await load();
		} catch (e) {
			toastError(e);
		}
	}
	// Monday first, as enigma2's repeat bits; names in the UI language
	const dayNames = $derived(
		Array.from({ length: 7 }, (_, i) => new Date(2024, 0, 1 + i).toLocaleDateString(locale(), { weekday: 'short' }).replace('.', ''))
	);
</script>

<div class="page">
	<div class="page-head">
		<div class="grow">
			<h1>{T('Timer')}</h1>
			<p>{timers.filter((t) => t.state < 3 && t.end > clock.now).length} {T('geplant')}</p>
		</div>
		<div class="seg">
			<button class:on={show === 'upcoming'} onclick={() => (show = 'upcoming')}>{T('Geplant')}</button>
			<button class:on={show === 'done'} onclick={() => (show = 'done')}>{T('Erledigt')}</button>
		</div>
		<button class="btn primary" onclick={openNew}><Plus size={17} /> {T('Neuer Timer')}</button>
	</div>

	{#if !loading && list.length === 0}
		<div class="panel empty">
			<AlarmClock size={40} strokeWidth={1.4} />
			<div>{show === 'upcoming' ? T('Keine Timer geplant. Im Programmführer kannst du Sendungen mit einem Klick aufnehmen.') : T('Noch keine erledigten Timer.')}</div>
			{#if show === 'upcoming'}<a class="btn" href="/epg">{T('Zum Programmführer')}</a>{/if}
		</div>
	{/if}

	{#each groups as g}
		<h3 class="day">{g.day}</h3>
		<div class="col" style="gap:8px">
			{#each g.items as t}
				<div class="timer panel" class:disabled={t.disabled} class:running={t.state === 2}>
					<div class="time">
						<b>{fmtTime(t.begin)}</b>
						<span class="tiny dim">{fmtTime(t.end)}</span>
					</div>
					<Picon ref={t.serviceRef} name={t.serviceName} size={34} />
					<div class="grow">
						<div class="row" style="gap:8px">
							<b class="ellipsis">{t.name}</b>
							{#if t.state === 2}<span class="chip rec"><span class="dot rec"></span> {T('Nimmt auf')}</span>{/if}
							{#if t.justplay}<span class="chip"><BellRing size={11} /> {T('Umschalten')}</span>{:else if t.state !== 2}<span class="chip"><CircleDot size={11} /> {T('Aufnahme')}</span>{/if}
							{#if t.repeated}<span class="chip"><Repeat size={11} /> {dayNames.filter((_, i) => t.repeated & (1 << i)).join(', ')}</span>{/if}
							{#if t.disabled}<span class="chip warn">{T('deaktiviert')}</span>{/if}
						</div>
						<div class="small muted ellipsis">{t.serviceName} · {fmtMinutes(t.end - t.begin)}{t.description ? ' · ' + t.description : ''}</div>
					</div>
					<button class="btn ghost icon sm" title={t.disabled ? T('Aktivieren') : T('Deaktivieren')} onclick={() => toggle(t)}>
						{#if t.disabled}<Play size={16} />{:else}<Pause size={16} />{/if}
					</button>
					<button class="btn ghost icon sm" title={T('Löschen')} onclick={() => (del = t)}><Trash2 size={16} /></button>
				</div>
			{/each}
		</div>
	{/each}
</div>

<Modal bind:open title={T('Neuer Timer')} width={560}>
	<div class="form">
		<label class="field">{T('Bouquet')}
			<select class="input" bind:value={bref}>{#each bouquets as b}<option value={b.ref}>{b.name}</option>{/each}</select>
		</label>
		<label class="field">{T('Sender')}
			<select class="input" bind:value={f.serviceRef}>{#each services as s}<option value={s.ref}>{s.name}</option>{/each}</select>
		</label>
		<label class="field span">{T('Titel')} <input class="input" placeholder={T('optional')} bind:value={f.name} /></label>
		<label class="field">{T('Datum')} <input class="input" type="date" bind:value={f.date} /></label>
		<div class="row">
			<label class="field grow">{T('Beginn')} <input class="input" type="time" bind:value={f.start} /></label>
			<label class="field grow">{T('Ende')} <input class="input" type="time" bind:value={f.end} /></label>
		</div>
		<div class="field span">{T('Wiederholen')}
			<div class="row wrap">
				{#each dayNames as d, i}
					<button class="btn sm" class:active={f.days.includes(i)} onclick={() => (f.days = f.days.includes(i) ? f.days.filter((x) => x !== i) : [...f.days, i])}>{d}</button>
				{/each}
			</div>
		</div>
		<label class="row small span"><span class="switch"><input type="checkbox" bind:checked={f.justplay} /><span></span></span> {T('Nur umschalten (keine Aufnahme)')}</label>
	</div>
	{#snippet footer()}
		<button class="btn" onclick={() => (open = false)}>{T('Abbrechen')}</button>
		<button class="btn primary" disabled={!f.serviceRef} onclick={create}>{T('Timer anlegen')}</button>
	{/snippet}
</Modal>

<Modal bind:open={() => !!del, (v) => { if (!v) del = null; }} title={T('Timer löschen?')} width={420}>
	<p class="muted" style="margin:0">„{del?.name}{T('“ am')} {del ? fmtRelDay(del.begin) : ''} {T('um')} {del ? fmtTime(del.begin) : ''}</p>
	{#snippet footer()}
		<button class="btn" onclick={() => (del = null)}>{T('Abbrechen')}</button>
		<button class="btn danger" onclick={remove}>{T('Löschen')}</button>
	{/snippet}
</Modal>

<style>
	.day {
		margin: 22px 0 10px;
		color: var(--text-2);
		font-size: 0.8rem;
		text-transform: uppercase;
		letter-spacing: 0.08em;
	}
	.timer {
		display: flex;
		align-items: center;
		gap: 14px;
		padding: 12px 14px;
	}
	.timer.disabled {
		opacity: 0.55;
	}
	.timer.running {
		border-color: rgba(255, 69, 58, 0.35);
		box-shadow: inset 3px 0 0 var(--rec);
	}
	.time {
		display: flex;
		flex-direction: column;
		width: 52px;
		flex: none;
	}
	.form {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 14px;
	}
	.span {
		grid-column: 1 / -1;
	}
	@media (max-width: 600px) {
		.form {
			grid-template-columns: 1fr;
		}
	}
</style>
