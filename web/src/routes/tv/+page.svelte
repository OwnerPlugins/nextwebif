<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { onMount, tick } from 'svelte';
	import { api } from '#lib/api';
	import { clock, live, play, player, toast, toastError, zapStep } from '#lib/state.svelte';
	import type { Bouquet, EpgEvent, Service } from '#lib/types';
	import { fmtTime, progress, remaining, fmtRelDay } from '#lib/util';
	import { dock } from '#lib/dock';
	import Picon from '#lib/components/Picon.svelte';
	import EventSheet from '#lib/components/EventSheet.svelte';
	import { Search, X, Tv, CircleDot, Play, Smartphone, MonitorPlay } from '@lucide/svelte';

	let radio = $state(localStorage.getItem('nw.tv.radio') === '1');
	let bouquets = $state<Bouquet[]>([]);
	let bref = $state(localStorage.getItem('nw.tv.bouquet') ?? '');
	let services = $state<Service[]>([]);
	let now = $state<Record<string, EpgEvent>>({});
	let filter = $state('');
	let searching = $state(false);
	let loading = $state(false);
	let schedule = $state<EpgEvent[]>([]);
	let sel = $state<EpgEvent | null>(null);
	// where a tap on a channel goes: play here (browser) or switch the TV
	let target = $state<'here' | 'tv'>((localStorage.getItem('nw.tv.target') as 'here' | 'tv') ?? 'here');
	let listEl = $state<HTMLDivElement>();

	async function loadBouquets() {
		bouquets = await api.bouquets(radio);
		if (!bouquets.find((b) => b.ref === bref)) bref = bouquets[0]?.ref ?? '';
	}

	async function loadServices() {
		if (!bref) return;
		loading = true;
		localStorage.setItem('nw.tv.bouquet', bref);
		try {
			const [svc, en] = await Promise.all([api.services(bref), api.epgNow(bref).catch(() => [] as EpgEvent[])]);
			services = svc;
			now = Object.fromEntries(en.map((e) => [e.serviceRef, e]));
			if (player.open && player.list.length === 0) player.list = svc.filter((s) => !s.marker);
		} catch (e) {
			toastError(e);
		} finally {
			loading = false;
		}
	}

	$effect(() => {
		localStorage.setItem('nw.tv.radio', radio ? '1' : '0');
		loadBouquets().catch(toastError);
	});
	$effect(() => {
		bref;
		loadServices();
	});
	$effect(() => localStorage.setItem('nw.tv.target', target));

	let visible = $derived(
		filter.trim()
			? services.filter((s) => !s.marker && (s.name.toLowerCase().includes(filter.toLowerCase()) || now[s.ref]?.title.toLowerCase().includes(filter.toLowerCase())))
			: services
	);

	// the service the details panel talks about
	let focusRef = $derived(target === 'here' && player.open ? player.ref : (live.status?.serviceRef ?? ''));
	let focusName = $derived(target === 'here' && player.open ? player.name : (live.status?.serviceName ?? ''));
	let focusNow = $derived(now[focusRef] ?? (live.status?.serviceRef === focusRef ? live.status?.event : undefined));

	let lastFocus = '';
	$effect(() => {
		const r = focusRef;
		if (!r || r === lastFocus) return;
		lastFocus = r;
		api.epgService(r).then((e) => (schedule = e.filter((x) => x.begin + x.duration > clock.now).slice(0, 10))).catch(() => (schedule = []));
		// keep the active channel in view
		tick().then(() => listEl?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }));
	});

	async function zapTv(s: { ref: string; name: string }) {
		try {
			await api.zap(s.ref);
			toast(`Am TV: ${s.name}`, 'ok', 1800);
		} catch (e) {
			toastError(e);
		}
	}

	function choose(s: Service) {
		if (target === 'here') play(s.ref, s.name, { list: services });
		else zapTv(s);
	}

	function isActive(s: Service) {
		return target === 'here' ? player.open && player.ref === s.ref : live.status?.serviceRef === s.ref;
	}

	async function record(e: EpgEvent) {
		try {
			await api.timerAdd({ serviceRef: e.serviceRef, eventId: e.id });
			toast(T('Aufnahme geplant: {title}', { title: e.title }), 'ok');
		} catch (err) {
			toastError(err);
		}
	}

	onMount(() => {
		const iv = setInterval(loadServices, 120000);
		return () => clearInterval(iv);
	});

	function keyNav(e: KeyboardEvent) {
		const t = e.target as HTMLElement;
		if (t.tagName === 'INPUT' || t.tagName === 'SELECT') return;
		if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
		e.preventDefault();
		if (target === 'here' && player.open) {
			zapStep(e.key === 'ArrowDown' ? 1 : -1);
			return;
		}
		const list = visible.filter((s) => !s.marker);
		const i = list.findIndex((s) => isActive(s));
		const n = list[Math.max(0, Math.min(list.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))];
		if (n) choose(n);
	}
</script>

<svelte:window onkeydown={keyNav} />

<div class="tv">
	<section class="stage">
		<div class="dock" use:dock>
			{#if !player.open}
				<div class="placeholder">
					<MonitorPlay size={40} strokeWidth={1.4} />
					<p>{T('Wähle einen Sender, um ihn hier anzusehen.')}</p>
					{#if live.status && !live.status.standby}
						<button class="btn primary" onclick={() => live.status && play(live.status.serviceRef, live.status.serviceName, { list: services })}>
							<Play size={15} fill="currentColor" /> {live.status.serviceName} {T('ansehen')}
						</button>
					{/if}
				</div>
			{/if}
		</div>

		<div class="details">
			{#if focusRef}
				<div class="dhead">
					<div class="grow">
						<div class="row" style="gap:8px">
							<b class="ellipsis dtitle">{focusNow?.title ?? focusName}</b>
						</div>
						<div class="small muted ellipsis">
							{focusName}{#if focusNow} · {fmtTime(focusNow.begin)}–{fmtTime(focusNow.begin + focusNow.duration)} · {remaining(focusNow, clock.now)}{/if}
						</div>
						{#if focusNow}<div class="bar"><i style="width:{progress(focusNow, clock.now) * 100}%"></i></div>{/if}
					</div>
					{#if target === 'here'}
						<button class="btn sm" onclick={() => zapTv({ ref: focusRef, name: focusName })} title={T('Auf dem Fernseher zeigen')}><Tv size={15} /> <span class="hide-sm">{T('Am TV')}</span></button>
					{:else}
						<button class="btn sm" onclick={() => play(focusRef, focusName, { list: services })}><Play size={14} fill="currentColor" /> <span class="hide-sm">{T('Hier')}</span></button>
					{/if}
					{#if focusNow}<button class="btn sm icon" onclick={() => focusNow && record(focusNow)} title={T('Aufnehmen')}><CircleDot size={16} color="var(--rec)" /></button>{/if}
				</div>
				<div class="sched hide-sm">
					<div class="section-title" style="margin-left:4px">{T('Als Nächstes')}</div>
					<div class="list-group">
						{#each schedule.slice(focusNow ? 1 : 0) as ev}
							<button class="ev" onclick={() => (sel = ev)}>
								<span class="t">{fmtTime(ev.begin)}</span>
								<div class="grow">
									<div class="ellipsis">{ev.title}</div>
									<div class="ellipsis small muted">{ev.begin > clock.now + 43200 ? fmtRelDay(ev.begin) + ' · ' : ''}{ev.short}</div>
								</div>
							</button>
						{:else}
							<div class="ev dim">{T('Keine Programmdaten')}</div>
						{/each}
					</div>
				</div>
			{/if}
		</div>
	</section>

	<aside class="channels">
		<div class="lhead">
			<div class="row">
				{#if searching}
					<div class="search grow">
						<Search size={15} />
						<!-- svelte-ignore a11y_autofocus -->
						<input class="input" placeholder={T('Sender oder Sendung')} bind:value={filter} autofocus />
					</div>
					<button class="btn ghost sm" onclick={() => ((searching = false), (filter = ''))}>{T('Abbrechen')}</button>
				{:else}
					<div class="seg grow target">
						<button class:on={target === 'here'} onclick={() => (target = 'here')}><Smartphone size={14} /> {T('Hier ansehen')}</button>
						<button class:on={target === 'tv'} onclick={() => (target = 'tv')}><Tv size={14} /> {T('Am TV')}</button>
					</div>
					<button class="btn icon" onclick={() => (searching = true)} aria-label={T('Suchen')}><Search size={17} /></button>
				{/if}
			</div>
			<div class="chips">
				<button class="chip-b" class:on={false} onclick={() => (radio = !radio)}>{radio ? T('Radio') : 'TV'} ⇄</button>
				{#each bouquets as b}
					<button class="chip-b" class:on={b.ref === bref} onclick={() => (bref = b.ref)}>{b.name}</button>
				{/each}
			</div>
		</div>

		<div class="scroll" bind:this={listEl}>
			{#if loading && services.length === 0}
				{#each Array(8) as _}<div class="sk"></div>{/each}
			{/if}
			{#each visible as s (s.ref + ':' + (s.number ?? s.name))}
				{#if s.marker}
					<div class="marker">{s.name}</div>
				{:else}
					{@const e = now[s.ref]}
					<button class="svc" data-active={isActive(s)} class:active={isActive(s)} onclick={() => choose(s)}>
						<span class="num">{s.number ?? ''}</span>
						<Picon ref={s.ref} name={s.name} size={30} />
						<div class="grow txt">
							<div class="row nm">
								<b class="ellipsis">{s.name}</b>
								{#if live.status?.serviceRef === s.ref && target === 'here'}<span class="ontv" title={T('Läuft am TV')}><Tv size={12} strokeWidth={2.4} /></span>{/if}
							</div>
							{#if e}
								<div class="ellipsis sub">{e.title}</div>
								<div class="bar thin"><i style="width:{progress(e, clock.now) * 100}%"></i></div>
							{:else}
								<div class="sub dim">{T('Keine Programmdaten')}</div>
							{/if}
						</div>
						{#if isActive(s)}<span class="eq" aria-hidden="true"><i></i><i></i><i></i></span>{/if}
					</button>
				{/if}
			{/each}
		</div>
	</aside>
</div>

<EventSheet bind:event={sel} />

<style>
	.tv {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 380px;
		gap: 20px;
		height: calc(100dvh - var(--nowbar));
		padding: 20px 24px;
	}

	/* ---------- stage ---------- */
	.stage {
		display: flex;
		flex-direction: column;
		gap: 18px;
		min-width: 0;
		min-height: 0;
	}
	.dock {
		position: relative;
		width: min(100%, calc((100dvh - var(--nowbar) - 240px) * 16 / 9));
		aspect-ratio: 16 / 9;
		border-radius: 14px;
		background: #0c0c0d;
		flex: none;
		margin: 0 auto;
	}
	.placeholder {
		position: absolute;
		inset: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 12px;
		padding: 20px;
		text-align: center;
		color: var(--text-2);
	}
	.placeholder p {
		margin: 0 0 4px;
		max-width: 320px;
	}
	.details {
		min-height: 0;
		overflow-y: auto;
		display: flex;
		flex-direction: column;
	}
	.dhead {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 0 2px;
	}
	.dtitle {
		font-size: 22px;
		font-weight: 700;
		letter-spacing: -0.02em;
	}
	.dhead .bar {
		margin-top: 8px;
		max-width: 420px;
	}
	.ev {
		display: flex;
		align-items: center;
		gap: 14px;
		width: 100%;
		padding: 11px 16px;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.ev:hover {
		background: var(--fill-4);
	}
	.ev .t {
		width: 42px;
		flex: none;
		color: var(--text-2);
		font-size: 14px;
	}

	/* ---------- channel list ---------- */
	.channels {
		display: flex;
		flex-direction: column;
		min-height: 0;
		background: var(--panel);
		border-radius: 14px;
		overflow: hidden;
	}
	.lhead {
		display: flex;
		flex-direction: column;
		gap: 10px;
		padding: 12px 12px 10px;
		border-bottom: 0.5px solid var(--line-2);
	}
	.target button {
		flex: 1;
	}
	.chips {
		display: flex;
		gap: 6px;
		overflow-x: auto;
		scrollbar-width: none;
		margin: 0 -12px;
		padding: 0 12px;
	}
	.chips::-webkit-scrollbar {
		display: none;
	}
	.chip-b {
		flex: none;
		height: 30px;
		padding: 0 13px;
		border: 0;
		border-radius: 15px;
		background: var(--fill-3);
		color: var(--text);
		font: inherit;
		font-size: 13.5px;
		font-weight: 500;
		cursor: pointer;
		white-space: nowrap;
	}
	.chip-b.on {
		background: #fff;
		color: #000;
		font-weight: 600;
	}
	.scroll {
		flex: 1;
		overflow-y: auto;
		overscroll-behavior: contain;
	}
	.marker {
		padding: 16px 16px 6px;
		font-size: 13px;
		font-weight: 600;
		color: var(--text-2);
	}
	.svc {
		display: flex;
		align-items: center;
		gap: 11px;
		width: 100%;
		padding: 9px 14px 9px 8px;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
		position: relative;
	}
	.svc::after {
		content: '';
		position: absolute;
		left: 88px;
		right: 0;
		bottom: 0;
		height: 0.5px;
		background: var(--line-2);
	}
	.svc:hover {
		background: var(--fill-4);
	}
	.svc:active {
		background: var(--fill-3);
	}
	.svc.active {
		background: var(--accent-soft);
	}
	.num {
		width: 22px;
		flex: none;
		text-align: right;
		font-size: 12px;
		color: var(--text-3);
	}
	.txt {
		display: flex;
		flex-direction: column;
		gap: 1px;
	}
	.nm {
		gap: 6px;
	}
	.nm b {
		font-size: 15px;
		font-weight: 600;
	}
	.sub {
		font-size: 13px;
		color: var(--text-2);
	}
	.bar.thin {
		height: 2px;
		margin-top: 5px;
		max-width: 160px;
	}
	.ontv {
		color: var(--text-3);
		display: grid;
	}
	.eq {
		display: flex;
		align-items: flex-end;
		gap: 2px;
		height: 14px;
		color: var(--accent);
	}
	.eq i {
		width: 3px;
		background: currentColor;
		border-radius: 1px;
		animation: eq 0.9s ease-in-out infinite;
	}
	.eq i:nth-child(2) {
		animation-delay: -0.3s;
	}
	.eq i:nth-child(3) {
		animation-delay: -0.6s;
	}
	@keyframes eq {
		0%,
		100% {
			height: 4px;
		}
		50% {
			height: 14px;
		}
	}
	.sk {
		height: 56px;
		margin: 2px 8px;
		border-radius: 10px;
		background: var(--fill-4);
		animation: pulse 1.2s infinite;
	}

	@media (max-width: 1100px) {
		.tv {
			grid-template-columns: minmax(0, 1fr) 320px;
		}
	}

	/* ---------- phone: player on top, channel list below, nothing moves ---------- */
	@media (max-width: 860px) {
		.tv {
			display: flex;
			flex-direction: column;
			gap: 0;
			padding: 0;
			height: calc(100dvh - var(--tabbar));
			background: #000;
		}
		.stage {
			flex: none;
			gap: 0;
			padding-top: env(safe-area-inset-top);
			background: #000;
		}
		.dock {
			border-radius: 0;
			width: 100%;
			background: #0c0c0d;
		}
		.placeholder p {
			font-size: 14px;
		}
		.details {
			overflow: visible;
			padding: 12px 16px 10px;
			background: #000;
		}
		.dtitle {
			font-size: 18px;
		}
		.channels {
			flex: 1;
			border-radius: 0;
			background: #000;
		}
		.lhead {
			padding: 4px 16px 10px;
			border-bottom: 0.5px solid var(--line-2);
		}
		.chips {
			margin: 0 -16px;
			padding: 0 16px;
		}
		.svc {
			padding: 10px 16px 10px 8px;
		}
		.svc.active {
			background: rgba(10, 132, 255, 0.14);
		}
		.scroll {
			padding-bottom: 12px;
		}
	}
</style>
