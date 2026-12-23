<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { tick } from 'svelte';
	import { api } from '#lib/api';
	import { clock, live, toastError } from '#lib/state.svelte';
	import type { Bouquet, EpgEvent, Service, Timer } from '#lib/types';
	import { fmtRelDay, fmtTime, fmtMinutes, debounce } from '#lib/util';
	import Picon from '#lib/components/Picon.svelte';
	import EventSheet from '#lib/components/EventSheet.svelte';
	import { Search, LayoutGrid, Clock, Sparkles, LoaderCircle } from '@lucide/svelte';

	const PX = 5; // pixel per minute
	const ROW = 64;

	let view = $state<'grid' | 'search'>('grid');
	let bouquets = $state<Bouquet[]>([]);
	let bref = $state(localStorage.getItem('nw.tv.bouquet') ?? '');
	let services = $state<Service[]>([]);
	let events = $state<Record<string, EpgEvent[]>>({});
	let timers = $state<Timer[]>([]);
	let loading = $state(false);
	let sel = $state<EpgEvent | null>(null);
	let scroller = $state<HTMLDivElement>();
	let chCol = $state<HTMLDivElement>();

	const dayStart = (offset: number) => {
		const d = new Date();
		d.setHours(0, 0, 0, 0);
		d.setDate(d.getDate() + offset);
		return Math.floor(d.getTime() / 1000);
	};
	let day = $state(0);
	let from = $derived(dayStart(day));
	let to = $derived(from + 86400 + 3 * 3600);
	const hours = Array.from({ length: 27 }, (_, i) => i);

	api.bouquets(false).then((b) => {
		bouquets = b;
		if (!b.find((x) => x.ref === bref)) bref = b[0]?.ref ?? '';
	}).catch(toastError);
	api.timers().then((t) => (timers = t)).catch(() => {});

	async function load() {
		if (!bref) return;
		loading = true;
		try {
			const [svc, evs] = await Promise.all([api.services(bref), api.epgMulti(bref, from, to)]);
			services = svc.filter((s) => !s.marker);
			const by: Record<string, EpgEvent[]> = {};
			for (const e of evs) (by[e.serviceRef] ??= []).push(e);
			for (const k in by) by[k].sort((a, b) => a.begin - b.begin);
			events = by;
			await tick();
			if (day === 0) scrollToTime(clock.now - 45 * 60);
			else scrollToTime(from + 18 * 3600);
		} catch (e) {
			toastError(e);
		} finally {
			loading = false;
		}
	}

	$effect(() => {
		bref;
		from;
		if (view === 'grid') load();
	});

	function scrollToTime(ts: number) {
		if (!scroller) return;
		scroller.scrollTo({ left: Math.max(0, ((ts - from) / 60) * PX), behavior: 'smooth' });
	}

	function hasTimer(e: EpgEvent) {
		return timers.some((t) => t.serviceRef === e.serviceRef && t.begin <= e.begin + 300 && t.end >= e.begin + e.duration - 300);
	}

	function style(e: EpgEvent) {
		const left = Math.max(0, ((e.begin - from) / 60) * PX);
		const right = ((e.begin + e.duration - from) / 60) * PX;
		return `left:${left}px;width:${Math.max(2, right - left - 3)}px`;
	}

	// ---- search ----
	let query = $state('');
	let results = $state<EpgEvent[]>([]);
	let searching = $state(false);
	const doSearch = debounce(async (q: string) => {
		if (q.trim().length < 2) {
			results = [];
			return;
		}
		searching = true;
		try {
			results = (await api.epgSearch(q.trim())).filter((e) => e.begin + e.duration > clock.now);
		} catch (e) {
			toastError(e);
		} finally {
			searching = false;
		}
	}, 350);
	$effect(() => {
		doSearch(query);
	});

	let nowX = $derived(((clock.now - from) / 60) * PX);
</script>

<div class="page epg">
	<div class="page-head">
		<div class="grow">
			<h1>{T('Programmführer')}</h1>
			<p>{view === 'grid' ? fmtRelDay(from) : T('Suche in allen Sendern')}</p>
		</div>
		<div class="seg">
			<button class:on={view === 'grid'} onclick={() => (view = 'grid')}><LayoutGrid size={15} /> {T('Raster')}</button>
			<button class:on={view === 'search'} onclick={() => (view = 'search')}><Search size={15} /> {T('Suche')}</button>
		</div>
	</div>

	{#if view === 'grid'}
		<div class="toolbar">
			<select class="input" bind:value={bref}>
				{#each bouquets as b}<option value={b.ref}>{b.name}</option>{/each}
			</select>
			<div class="days">
				{#each Array(8) as _, i}
					<button class="btn sm" class:active={day === i - 1} onclick={() => (day = i - 1)}>{fmtRelDay(dayStart(i - 1))}</button>
				{/each}
			</div>
			<span class="spacer"></span>
			{#if day === 0}<button class="btn sm" onclick={() => scrollToTime(clock.now - 45 * 60)}><Clock size={15} /> {T('Jetzt')}</button>{/if}
			<button class="btn sm" onclick={() => scrollToTime(from + 20 * 3600 - 30 * 60)}><Sparkles size={15} /> 20:15</button>
			{#if loading}<LoaderCircle size={18} class="spin" />{/if}
		</div>

		<div class="grid panel">
			<div class="channels" bind:this={chCol}>
				<div class="corner"></div>
				{#each services as s}
					<div class="ch" style="height:{ROW}px" class:onair={live.status?.serviceRef === s.ref}>
						<Picon ref={s.ref} name={s.name} size={26} />
						<span class="ellipsis small">{s.name}</span>
					</div>
				{/each}
			</div>
			<div class="timeline" bind:this={scroller} onscroll={() => chCol && scroller && (chCol.scrollTop = scroller.scrollTop)}>
				<div class="inner" style="width:{27 * 60 * PX}px">
					<div class="hours">
						{#each hours as h}
							<div class="hour" style="left:{h * 60 * PX}px">{String(h % 24).padStart(2, '0')}:00</div>
						{/each}
					</div>
					{#if nowX > 0 && nowX < 27 * 60 * PX}<div class="nowline" style="left:{nowX}px"></div>{/if}
					{#each services as s}
						<div class="lane" style="height:{ROW}px">
							{#each events[s.ref] ?? [] as e (e.id + '-' + e.begin)}
								{#if e.begin + e.duration > from && e.begin < to}
									<div
										role="button"
										tabindex="0"
										onkeydown={(k) => k.key === 'Enter' && (sel = e)}
										class="ev"
										class:past={e.begin + e.duration < clock.now}
										class:live={e.begin <= clock.now && e.begin + e.duration > clock.now}
										class:timer={hasTimer(e)}
										style={style(e)}
										onclick={() => (sel = e)}
										title="{e.title} · {fmtTime(e.begin)}"
									>
										<div class="evtxt">
											<b class="ellipsis">{e.title}</b>
											<span class="ellipsis tiny">{fmtTime(e.begin)} · {e.short}</span>
										</div>
									</div>
								{/if}
							{/each}
						</div>
					{/each}
				</div>
			</div>
		</div>
	{:else}
		<div class="search big">
			<Search size={18} />
			<!-- svelte-ignore a11y_autofocus -->
			<input class="input" placeholder={T('Titel suchen, z. B. Tatort, Champions League, Kuruluş …')} bind:value={query} autofocus />
			{#if searching}<LoaderCircle size={18} class="spin" style="position:absolute;right:14px" />{/if}
		</div>
		<div class="results">
			{#each results as e}
				<button class="res panel" onclick={() => (sel = e)}>
					<div class="when">
						<b>{fmtTime(e.begin)}</b>
						<span class="tiny dim">{fmtRelDay(e.begin)}</span>
					</div>
					<Picon ref={e.serviceRef} name={e.serviceName} size={30} />
					<div class="grow">
						<div class="ellipsis"><b>{e.title}</b> {#if hasTimer(e)}<span class="chip rec">{T('Timer')}</span>{/if}</div>
						<div class="ellipsis small muted">{e.serviceName} · {fmtMinutes(e.duration)} · {e.short}</div>
					</div>
				</button>
			{:else}
				{#if query.length >= 2 && !searching}<div class="empty">{T('Nichts gefunden.')}</div>{/if}
			{/each}
		</div>
	{/if}
</div>

<EventSheet bind:event={sel} />

<style>
	.epg {
		max-width: none;
	}
	.toolbar {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 14px;
		flex-wrap: wrap;
	}
	.toolbar select {
		width: 220px;
	}
	.days {
		display: flex;
		gap: 4px;
		overflow-x: auto;
	}
	.toolbar :global(.spin),
	.search :global(.spin) {
		animation: spin 1s linear infinite;
		color: var(--accent);
	}
	@keyframes spin {
		to {
			rotate: 360deg;
		}
	}
	.grid {
		display: flex;
		overflow: hidden;
		height: calc(100dvh - 210px - var(--nowbar));
		min-height: 400px;
	}
	.channels {
		flex: none;
		width: 190px;
		border-right: 1px solid var(--line);
		overflow: hidden;
		background: rgba(28, 28, 30, 0.6);
	}
	.corner {
		position: sticky;
		top: 0;
		height: 34px;
		border-bottom: 1px solid var(--line);
	}
	.ch {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 0 12px;
		border-bottom: 1px solid var(--line);
	}
	.ch.onair {
		background: rgba(48, 209, 88, 0.07);
	}
	.timeline {
		flex: 1;
		overflow: auto;
		position: relative;
	}
	.inner {
		position: relative;
	}
	.hours {
		position: sticky;
		top: 0;
		z-index: 3;
		height: 34px;
		background: rgba(28, 28, 30, 0.95);
		border-bottom: 1px solid var(--line);
		backdrop-filter: blur(8px);
	}
	.hour {
		position: absolute;
		top: 0;
		height: 34px;
		display: flex;
		align-items: center;
		padding-left: 8px;
		font-size: 0.75rem;
		color: var(--text-3);
		border-left: 1px solid var(--line);
	}
	.nowline {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 2px;
		background: var(--rec);
		z-index: 2;
		box-shadow: 0 0 12px var(--rec);
	}
	.lane {
		position: relative;
		border-bottom: 1px solid var(--line);
	}
	.ev {
		position: absolute;
		top: 5px;
		bottom: 5px;
		display: flex;
		flex-direction: column;
		justify-content: center;
		gap: 2px;
		padding: 0;
		border-radius: 9px;
		border: 1px solid var(--line);
		background: rgba(58, 58, 60, 0.55);
		color: var(--text);
		font: inherit;
		font-size: 0.82rem;
		text-align: left;
		cursor: pointer;
		overflow: clip;
		transition: background 0.15s;
	}
	.ev:hover {
		background: rgba(58, 58, 60, 0.85);
		z-index: 1;
	}
	.ev.past {
		opacity: 0.45;
	}
	.ev.live {
		background: rgba(10, 132, 255, 0.26);
		border-color: rgba(10, 132, 255, 0.45);
	}
	.ev.timer {
		box-shadow: inset 3px 0 0 var(--rec);
	}
	.ev span {
		color: var(--text-2);
	}
	.evtxt {
		position: sticky;
		left: 0;
		padding: 0 10px;
		display: flex;
		flex-direction: column;
		gap: 2px;
		align-self: flex-start;
		width: fit-content;
		max-width: min(100%, 280px);
		min-width: 0;
	}
	.evtxt > * {
		display: block;
	}
	.search.big {
		max-width: 720px;
		margin-bottom: 18px;
	}
	.search.big .input {
		height: 48px;
		font-size: 1rem;
		border-radius: 14px;
	}
	.results {
		display: flex;
		flex-direction: column;
		gap: 8px;
		max-width: 920px;
	}
	.res {
		display: flex;
		align-items: center;
		gap: 14px;
		padding: 12px 14px;
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.res:hover {
		border-color: var(--line-2);
	}
	.when {
		display: flex;
		flex-direction: column;
		width: 64px;
		flex: none;
	}
	@media (max-width: 860px) {
		.channels {
			width: 64px;
		}
		.ch span {
			display: none;
		}
		.ch {
			padding: 0 8px;
		}
		.grid {
			height: calc(100dvh - 300px);
		}
	}
</style>
