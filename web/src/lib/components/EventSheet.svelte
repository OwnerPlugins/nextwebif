<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import Modal from './Modal.svelte';
	import Picon from './Picon.svelte';
	import type { EpgEvent } from '#lib/types';
	import { api } from '#lib/api';
	import { clock, play, toast, toastError } from '#lib/state.svelte';
	import { fmtMinutes, fmtRelDay, fmtTime, progress } from '#lib/util';
	import { CircleDot, Tv, MonitorPlay, BellRing } from '@lucide/svelte';
	import { goto } from '$app/navigation';

	let { event = $bindable(null) }: { event: EpgEvent | null } = $props();
	let open = $state(false);
	$effect(() => {
		open = !!event;
	});
	$effect(() => {
		if (!open) event = null;
	});

	let running = $derived(event ? event.begin <= clock.now && event.begin + event.duration > clock.now : false);
	let future = $derived(event ? event.begin > clock.now : false);

	async function zap() {
		if (!event) return;
		try {
			await api.zap(event.serviceRef);
			toast(T('Umgeschaltet auf {name}', { name: event.serviceName }), 'ok');
		} catch (e) {
			toastError(e);
		}
	}
	async function record() {
		if (!event) return;
		try {
			await api.timerAdd({ serviceRef: event.serviceRef, eventId: event.id });
			toast(T('Aufnahme geplant: {title}', { title: event.title }), 'ok');
			open = false;
		} catch (e) {
			toastError(e);
		}
	}
	async function remind() {
		if (!event) return;
		try {
			await api.timerAdd({
				serviceRef: event.serviceRef, name: event.title, description: event.short,
				begin: event.begin - 60, end: event.begin + 60, justplay: true
			});
			toast(T('Umschalt-Timer gesetzt: {title}', { title: event.title }), 'ok');
			open = false;
		} catch (e) {
			toastError(e);
		}
	}
	function watch() {
		if (!event) return;
		play(event.serviceRef, event.serviceName);
		open = false;
		goto('/tv');
	}
</script>

<Modal bind:open title="" width={620}>
	{#if event}
		<div class="head">
			<Picon ref={event.serviceRef} name={event.serviceName} size={40} />
			<div class="grow">
				<div class="small muted">{event.serviceName}</div>
				<div class="small dim">{fmtRelDay(event.begin)} · {fmtTime(event.begin)} – {fmtTime(event.begin + event.duration)} · {fmtMinutes(event.duration)}</div>
			</div>
			{#if running}<span class="chip ok">{T('läuft')}</span>{/if}
		</div>
		<h1 class="title">{event.title}</h1>
		{#if running}<div class="bar" style="margin:10px 0 4px"><i style="width:{progress(event, clock.now) * 100}%"></i></div>{/if}
		{#if event.short}<p class="short">{event.short}</p>{/if}
		{#if event.long && event.long !== event.short}<p class="long">{event.long}</p>{/if}
		<div class="actions">
			<button class="btn primary" onclick={zap}><Tv size={17} /> {T('Auf Receiver umschalten')}</button>
			<button class="btn" onclick={watch}><MonitorPlay size={17} /> {T('Im Browser ansehen')}</button>
			{#if running || future}
				<button class="btn" onclick={record}><CircleDot size={17} color="var(--rec)" /> {T('Aufnehmen')}</button>
			{/if}
			{#if future}<button class="btn" onclick={remind}><BellRing size={17} /> {T('Erinnern')}</button>{/if}
		</div>
	{/if}
</Modal>

<style>
	.head {
		display: flex;
		gap: 12px;
		align-items: center;
	}
	.title {
		margin-top: 16px;
		font-size: 1.6rem;
	}
	.short {
		color: var(--accent-2);
		font-weight: 550;
		margin: 8px 0 0;
	}
	.long {
		color: var(--text-2);
		white-space: pre-line;
		margin: 10px 0 0;
		max-height: 40vh;
		overflow: auto;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
		margin-top: 22px;
	}
</style>
