<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { onMount } from 'svelte';
	import { api, urls } from '#lib/api';
	import { live, toastError } from '#lib/state.svelte';
	import { KEY, keyboardMap } from '#lib/keys';
	import Picon from '#lib/components/Picon.svelte';
	import {
		Power, VolumeX, Plus, Minus, ChevronUp, ChevronDown, ChevronLeft, ChevronRight, Undo2, Menu, Info, CalendarDays,
		Play, Pause, Square, Rewind, FastForward, CircleDot, Type, AudioLines, Subtitles, Film, Tv, Radio, Grid3x3,
		Monitor, RefreshCw, Ellipsis, Delete
	} from '@lucide/svelte';

	// ---- sending keys ----
	let flash = $state<number | null>(null);
	async function send(code: number, long = false) {
		flash = code;
		setTimeout(() => flash === code && (flash = null), 160);
		navigator.vibrate?.(6);
		try {
			await api.key(code, long);
			if (screenOpen) refresh(500);
		} catch (e) {
			toastError(e);
		}
	}

	// press & hold = long key press
	let holdT: ReturnType<typeof setTimeout>;
	let held = false;
	const press = (code: number) => ({
		onpointerdown: (e: PointerEvent) => {
			(e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
			held = false;
			clearTimeout(holdT);
			holdT = setTimeout(() => {
				held = true;
				send(code, true);
			}, 600);
		},
		onpointerup: () => {
			clearTimeout(holdT);
			if (!held) send(code);
		},
		onpointercancel: () => clearTimeout(holdT),
		oncontextmenu: (e: Event) => e.preventDefault()
	});

	// ---- touch surface (Apple TV Remote style) ----
	let surfaceMode = $state<'touch' | 'dpad'>((localStorage.getItem('nw.remote.surface') as 'touch' | 'dpad') ?? 'touch');
	$effect(() => localStorage.setItem('nw.remote.surface', surfaceMode));
	let tx = 0, ty = 0, tt = 0, moved = false, steps = 0;
	let dot = $state<{ x: number; y: number } | null>(null);
	let arrow = $state<'up' | 'down' | 'left' | 'right' | null>(null);
	const STEP = 42;
	function tdown(e: PointerEvent) {
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
		tx = e.clientX;
		ty = e.clientY;
		tt = performance.now();
		moved = false;
		steps = 0;
		dot = { x: e.clientX - r.left, y: e.clientY - r.top };
	}
	function tmove(e: PointerEvent) {
		if (!dot) return;
		const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
		dot = { x: e.clientX - r.left, y: e.clientY - r.top };
		const dx = e.clientX - tx;
		const dy = e.clientY - ty;
		if (Math.max(Math.abs(dx), Math.abs(dy)) < STEP) return;
		moved = true;
		let dir: 'up' | 'down' | 'left' | 'right';
		if (Math.abs(dx) > Math.abs(dy)) dir = dx > 0 ? 'right' : 'left';
		else dir = dy > 0 ? 'down' : 'up';
		tx = e.clientX;
		ty = e.clientY;
		steps++;
		arrow = dir;
		setTimeout(() => arrow === dir && (arrow = null), 260);
		send({ up: KEY.UP, down: KEY.DOWN, left: KEY.LEFT, right: KEY.RIGHT }[dir]);
	}
	function tup() {
		if (!dot) return;
		const dt = performance.now() - tt;
		dot = null;
		if (!moved && dt < 400) send(KEY.OK);
		else if (!moved && dt >= 400) send(KEY.OK, true);
	}

	// ---- sheets ----
	let sheet = $state<'' | 'num' | 'more'>('');
	let digits = $state('');
	function digit(d: number) {
		digits = (digits + d).slice(-4);
		send([KEY.K0, KEY.K1, KEY.K2, KEY.K3, KEY.K4, KEY.K5, KEY.K6, KEY.K7, KEY.K8, KEY.K9][d]);
	}

	// ---- screen preview ----
	let screenOpen = $state(localStorage.getItem('nw.remote.screen') !== '0');
	let shot = $state('');
	let shotMode = $state<'all' | 'osd' | 'video'>('all');
	let refreshT: ReturnType<typeof setTimeout>;
	$effect(() => localStorage.setItem('nw.remote.screen', screenOpen ? '1' : '0'));
	function refresh(delay = 0) {
		clearTimeout(refreshT);
		refreshT = setTimeout(() => {
			const u = urls.screenshot(shotMode, 1280);
			const img = new Image();
			img.onload = () => (shot = u);
			img.src = u;
		}, delay);
	}

	function onkey(e: KeyboardEvent) {
		const t = e.target as HTMLElement;
		if (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || e.metaKey || e.ctrlKey) return;
		const code = keyboardMap[e.key];
		if (code) {
			e.preventDefault();
			send(code);
		}
	}

	onMount(() => {
		refresh();
		const iv = setInterval(() => screenOpen && document.visibilityState === 'visible' && refresh(), 4000);
		return () => clearInterval(iv);
	});

	let st = $derived(live.status);
</script>

<svelte:window onkeydown={onkey} />

<div class="remote">
	<!-- what's on the TV -->
	<section class="screen" class:open={screenOpen}>
		<button class="tvbar" onclick={() => (screenOpen = !screenOpen)}>
			{#if st}<Picon ref={st.serviceRef} name={st.serviceName} size={26} />{/if}
			<div class="grow">
				<b class="ellipsis">{st?.standby ? T('Standby') : (st?.serviceName ?? T('Receiver'))}</b>
				<span class="ellipsis small muted">{st?.event?.title ?? ''}</span>
			</div>
			<span class="small accent">{screenOpen ? T('Bild aus') : T('Bild zeigen')}</span>
		</button>
		{#if screenOpen}
			<div class="shot">
				{#if shot}<img src={shot} alt={T('Bildschirm des Receivers')} />{/if}
				<div class="shotbar">
					<div class="seg mini">
						<button class:on={shotMode === 'all'} onclick={() => ((shotMode = 'all'), refresh())}>{T('Alles')}</button>
						<button class:on={shotMode === 'osd'} onclick={() => ((shotMode = 'osd'), refresh())}>OSD</button>
						<button class:on={shotMode === 'video'} onclick={() => ((shotMode = 'video'), refresh())}>{T('Bild')}</button>
					</div>
					<button class="rb s" onclick={() => refresh()} aria-label={T('Aktualisieren')}><RefreshCw size={15} /></button>
				</div>
			</div>
		{/if}
	</section>

	<!-- the remote -->
	<section class="rc">
		<div class="toprow">
			<button class="rb" class:hit={flash === KEY.POWER} {...press(KEY.POWER)} aria-label={T('Ein/Aus')}><Power size={20} strokeWidth={2.3} color="var(--danger)" /></button>
			<div class="seg surf">
				<button class:on={surfaceMode === 'touch'} onclick={() => (surfaceMode = 'touch')}>{T('Touch')}</button>
				<button class:on={surfaceMode === 'dpad'} onclick={() => (surfaceMode = 'dpad')}>{T('Tasten')}</button>
			</div>
			<button class="rb" class:hit={flash === KEY.MUTE} {...press(KEY.MUTE)} aria-label={T('Stumm')}>
				<VolumeX size={20} color={st?.muted ? 'var(--warn)' : undefined} />
			</button>
		</div>

		{#if surfaceMode === 'touch'}
			<div
				class="surface"
				onpointerdown={tdown}
				onpointermove={tmove}
				onpointerup={tup}
				onpointercancel={() => (dot = null)}
				role="application"
				aria-label={T('Touchfläche: wischen zum Navigieren, tippen für OK')}
			>
				<span class="edge up" class:on={arrow === 'up'}><ChevronUp size={22} /></span>
				<span class="edge down" class:on={arrow === 'down'}><ChevronDown size={22} /></span>
				<span class="edge left" class:on={arrow === 'left'}><ChevronLeft size={22} /></span>
				<span class="edge right" class:on={arrow === 'right'}><ChevronRight size={22} /></span>
				{#if dot}<span class="touch" style="left:{dot.x}px;top:{dot.y}px"></span>{/if}
				<span class="hint">{T('Wischen zum Navigieren')}<br />{T('Tippen für OK')}</span>
			</div>
		{:else}
			<div class="dpad">
				<button class="d up" class:hit={flash === KEY.UP} {...press(KEY.UP)} aria-label={T('Hoch')}><ChevronUp size={28} /></button>
				<button class="d left" class:hit={flash === KEY.LEFT} {...press(KEY.LEFT)} aria-label={T('Links')}><ChevronLeft size={28} /></button>
				<button class="ok" class:hit={flash === KEY.OK} {...press(KEY.OK)}>OK</button>
				<button class="d right" class:hit={flash === KEY.RIGHT} {...press(KEY.RIGHT)} aria-label={T('Rechts')}><ChevronRight size={28} /></button>
				<button class="d down" class:hit={flash === KEY.DOWN} {...press(KEY.DOWN)} aria-label={T('Runter')}><ChevronDown size={28} /></button>
			</div>
		{/if}

		<div class="keys4">
			<button class="kb" class:hit={flash === KEY.EXIT} {...press(KEY.EXIT)}><Undo2 size={21} /><span>{T('Zurück')}</span></button>
			<button class="kb" class:hit={flash === KEY.MENU} {...press(KEY.MENU)}><Menu size={21} /><span>{T('Menü')}</span></button>
			<button class="kb" class:hit={flash === KEY.EPG} {...press(KEY.EPG)}><CalendarDays size={21} /><span>EPG</span></button>
			<button class="kb" class:hit={flash === KEY.INFO} {...press(KEY.INFO)}><Info size={21} /><span>{T('Info')}</span></button>
		</div>

		<div class="rockers">
			<div class="rocker">
				<button class:hit={flash === KEY.VOLUP} {...press(KEY.VOLUP)} aria-label={T('Lauter')}><Plus size={22} /></button>
				<span>VOL</span>
				<button class:hit={flash === KEY.VOLDOWN} {...press(KEY.VOLDOWN)} aria-label={T('Leiser')}><Minus size={22} /></button>
			</div>
			<div class="midkeys">
				<button class="rb big" class:hit={flash === KEY.PLAYPAUSE} {...press(KEY.PLAYPAUSE)} aria-label={T('Play/Pause')}>
					<Play size={16} fill="currentColor" /><Pause size={16} fill="currentColor" />
				</button>
				<button class="rb big" onclick={() => ((sheet = 'num'), (digits = ''))} aria-label={T('Zifferntasten')}><Grid3x3 size={21} /></button>
				<button class="rb big" onclick={() => (sheet = 'more')} aria-label={T('Weitere Tasten')}><Ellipsis size={22} /></button>
			</div>
			<div class="rocker">
				<button class:hit={flash === KEY.CHUP} {...press(KEY.CHUP)} aria-label={T('Programm hoch')}><ChevronUp size={22} /></button>
				<span>CH</span>
				<button class:hit={flash === KEY.CHDOWN} {...press(KEY.CHDOWN)} aria-label={T('Programm runter')}><ChevronDown size={22} /></button>
			</div>
		</div>

		<div class="colors">
			<button class="c red" {...press(KEY.RED)} aria-label={T('Rot')}></button>
			<button class="c green" {...press(KEY.GREEN)} aria-label={T('Grün')}></button>
			<button class="c yellow" {...press(KEY.YELLOW)} aria-label={T('Gelb')}></button>
			<button class="c blue" {...press(KEY.BLUE)} aria-label={T('Blau')}></button>
		</div>
		<p class="tiny dim hint2 hide-sm">{T('Tastatur: Pfeile, Enter, Esc, 0–9, M Menü, E EPG, I Info, R G Y B, +/− · Gedrückt halten = langer Druck')}</p>
	</section>
</div>

{#if sheet}
	<button class="scrim" onclick={() => (sheet = '')} aria-label={T('Schließen')}></button>
	<div class="sheet">
		<div class="grabber"></div>
		{#if sheet === 'num'}
			<div class="digits">{digits || ' '}</div>
			<div class="pad">
				{#each [1, 2, 3, 4, 5, 6, 7, 8, 9] as d}
					<button class="pk" onclick={() => digit(d)}>{d}</button>
				{/each}
				<button class="pk fn" onclick={() => send(KEY.PREV)}>‹</button>
				<button class="pk" onclick={() => digit(0)}>0</button>
				<button class="pk fn" onclick={() => send(KEY.NEXT)}>›</button>
			</div>
			<div class="row sheetfoot">
				<button class="btn grow" onclick={() => send(KEY.EXIT)}><Delete size={16} /> {T('Abbrechen')}</button>
				<button class="btn primary grow" onclick={() => ((sheet = ''), send(KEY.OK))}>OK</button>
			</div>
		{:else}
			<div class="moregrid">
				<button class="mk" {...press(KEY.REWIND)}><Rewind size={22} /><span>{T('Zurück')}</span></button>
				<button class="mk" {...press(KEY.PLAY)}><Play size={22} /><span>{T('Play')}</span></button>
				<button class="mk" {...press(KEY.PAUSE)}><Pause size={22} /><span>{T('Pause')}</span></button>
				<button class="mk" {...press(KEY.FASTFORWARD)}><FastForward size={22} /><span>{T('Vor')}</span></button>
				<button class="mk" {...press(KEY.STOP)}><Square size={20} /><span>{T('Stopp')}</span></button>
				<button class="mk rec" {...press(KEY.RECORD)}><CircleDot size={22} /><span>{T('Aufnahme')}</span></button>
				<button class="mk" {...press(KEY.VIDEO)}><Film size={22} /><span>{T('Aufnahmen')}</span></button>
				<button class="mk" {...press(KEY.TEXT)}><Type size={22} /><span>{T('Videotext')}</span></button>
				<button class="mk" {...press(KEY.AUDIO)}><AudioLines size={22} /><span>{T('Audio')}</span></button>
				<button class="mk" {...press(KEY.SUBTITLE)}><Subtitles size={22} /><span>{T('Untertitel')}</span></button>
				<button class="mk" {...press(KEY.TV)}><Tv size={22} /><span>TV</span></button>
				<button class="mk" {...press(KEY.RADIO)}><Radio size={22} /><span>{T('Radio')}</span></button>
				<button class="mk" {...press(KEY.HELP)}><Monitor size={22} /><span>{T('Hilfe')}</span></button>
			</div>
		{/if}
	</div>
{/if}

<style>
	.remote {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 360px;
		gap: 28px;
		align-items: start;
		padding: 24px clamp(16px, 3vw, 40px) calc(var(--nowbar) + 30px);
		max-width: 1500px;
		margin: 0 auto;
	}

	/* ---------- screen ---------- */
	.screen {
		background: var(--panel);
		border-radius: 14px;
		overflow: hidden;
		position: sticky;
		top: 24px;
	}
	.tvbar {
		display: flex;
		align-items: center;
		gap: 10px;
		width: 100%;
		padding: 10px 14px;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.tvbar .grow {
		display: flex;
		flex-direction: column;
	}
	.accent {
		color: var(--accent-text);
	}
	.shot {
		position: relative;
		aspect-ratio: 16/9;
		background: #000;
	}
	.shot img {
		width: 100%;
		height: 100%;
		object-fit: contain;
		display: block;
	}
	.shotbar {
		position: absolute;
		left: 10px;
		right: 10px;
		bottom: 10px;
		display: flex;
		justify-content: space-between;
		align-items: center;
	}
	.seg.mini {
		background: rgba(30, 30, 32, 0.7);
		backdrop-filter: blur(20px);
		-webkit-backdrop-filter: blur(20px);
	}

	/* ---------- remote ---------- */
	.rc {
		display: flex;
		flex-direction: column;
		gap: 18px;
		user-select: none;
		-webkit-user-select: none;
		touch-action: manipulation;
	}
	.toprow {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	.rb {
		width: 48px;
		height: 48px;
		border-radius: 50%;
		border: 0;
		background: var(--panel-2);
		color: var(--text);
		display: grid;
		place-items: center;
		cursor: pointer;
		transition:
			transform 0.1s,
			background 0.15s;
	}
	.rb.s {
		width: 34px;
		height: 34px;
		background: rgba(30, 30, 32, 0.7);
		backdrop-filter: blur(20px);
	}
	.rb.big {
		width: 58px;
		height: 58px;
		display: flex;
		justify-content: center;
		align-items: center;
		gap: 1px;
	}
	.rb:active,
	.rb.hit {
		transform: scale(0.92);
		background: var(--panel-3);
	}

	.surface {
		position: relative;
		aspect-ratio: 1;
		border-radius: 28px;
		background: var(--panel);
		touch-action: none;
		overflow: hidden;
		cursor: pointer;
	}
	.edge {
		position: absolute;
		color: var(--text-3);
		transition:
			color 0.15s,
			transform 0.15s;
		display: grid;
	}
	.edge.on {
		color: var(--text);
		transform: scale(1.25);
	}
	.edge.up {
		top: 14px;
		left: 50%;
		translate: -50% 0;
	}
	.edge.down {
		bottom: 14px;
		left: 50%;
		translate: -50% 0;
	}
	.edge.left {
		left: 14px;
		top: 50%;
		translate: 0 -50%;
	}
	.edge.right {
		right: 14px;
		top: 50%;
		translate: 0 -50%;
	}
	.hint {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		text-align: center;
		font-size: 13px;
		color: var(--text-3);
		pointer-events: none;
	}
	.touch {
		position: absolute;
		width: 64px;
		height: 64px;
		margin: -32px 0 0 -32px;
		border-radius: 50%;
		background: rgba(255, 255, 255, 0.14);
		pointer-events: none;
	}

	.dpad {
		position: relative;
		width: 100%;
		max-width: 300px;
		aspect-ratio: 1;
		margin: 0 auto;
		border-radius: 50%;
		background: var(--panel);
	}
	.d {
		position: absolute;
		width: 33%;
		height: 33%;
		border: 0;
		background: none;
		color: var(--text-2);
		display: grid;
		place-items: center;
		cursor: pointer;
		border-radius: 50%;
	}
	.d:active,
	.d.hit {
		color: #fff;
		background: var(--fill-4);
	}
	.d.up {
		top: 0;
		left: 33.5%;
	}
	.d.down {
		bottom: 0;
		left: 33.5%;
	}
	.d.left {
		left: 0;
		top: 33.5%;
	}
	.d.right {
		right: 0;
		top: 33.5%;
	}
	.ok {
		position: absolute;
		left: 50%;
		top: 50%;
		translate: -50% -50%;
		width: 36%;
		height: 36%;
		border-radius: 50%;
		border: 0;
		background: var(--panel-2);
		color: #fff;
		font: inherit;
		font-weight: 700;
		font-size: 17px;
		cursor: pointer;
	}
	.ok:active,
	.ok.hit {
		background: var(--panel-3);
	}

	.keys4 {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 10px;
	}
	.kb {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		padding: 0;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		font-size: 11.5px;
		color: var(--text-2);
		cursor: pointer;
	}
	.kb :global(svg) {
		box-sizing: content-box;
		padding: 15px;
		border-radius: 50%;
		background: var(--panel-2);
		color: var(--text);
		transition: transform 0.1s;
	}
	.kb:active :global(svg),
	.kb.hit :global(svg) {
		transform: scale(0.92);
		background: var(--panel-3);
	}

	.rockers {
		display: flex;
		justify-content: space-between;
		align-items: center;
	}
	.rocker {
		display: flex;
		flex-direction: column;
		align-items: center;
		width: 60px;
		border-radius: 30px;
		background: var(--panel-2);
		overflow: hidden;
	}
	.rocker button {
		width: 60px;
		height: 62px;
		border: 0;
		background: none;
		color: var(--text);
		display: grid;
		place-items: center;
		cursor: pointer;
	}
	.rocker button:active,
	.rocker button.hit {
		background: var(--panel-3);
	}
	.rocker span {
		font-size: 10.5px;
		font-weight: 700;
		color: var(--text-3);
		letter-spacing: 0.04em;
	}
	.midkeys {
		display: flex;
		flex-direction: column;
		gap: 12px;
		align-items: center;
	}
	.midkeys {
		flex-direction: row;
	}

	.colors {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 10px;
	}
	.c {
		height: 30px;
		border: 0;
		border-radius: 15px;
		cursor: pointer;
		transition: transform 0.1s, opacity 0.1s;
	}
	.c:active {
		transform: scale(0.94);
		opacity: 0.8;
	}
	.red {
		background: #ff453a;
	}
	.green {
		background: #30d158;
	}
	.yellow {
		background: #ffd60a;
	}
	.blue {
		background: #0a84ff;
	}
	.hint2 {
		margin: 0;
		text-align: center;
	}

	/* ---------- bottom sheet ---------- */
	.scrim {
		position: fixed;
		inset: 0;
		z-index: 90;
		border: 0;
		background: rgba(0, 0, 0, 0.45);
		animation: fade 0.2s;
	}
	.sheet {
		position: fixed;
		z-index: 91;
		left: 50%;
		bottom: 0;
		translate: -50% 0;
		width: min(440px, 100%);
		padding: 8px 18px calc(18px + env(safe-area-inset-bottom));
		border-radius: 16px 16px 0 0;
		background: #1c1c1e;
		animation: up 0.3s cubic-bezier(0.2, 0.8, 0.2, 1);
	}
	@keyframes up {
		from {
			transform: translateY(100%);
		}
	}
	@keyframes fade {
		from {
			opacity: 0;
		}
	}
	.grabber {
		width: 36px;
		height: 5px;
		border-radius: 3px;
		background: var(--fill);
		margin: 0 auto 12px;
	}
	.digits {
		text-align: center;
		font-family: var(--font-rounded);
		font-size: 34px;
		font-weight: 300;
		letter-spacing: 0.12em;
		height: 46px;
		margin-bottom: 8px;
	}
	.pad {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 14px 22px;
		padding: 0 14px;
		justify-items: center;
	}
	.pk {
		width: 74px;
		height: 74px;
		border-radius: 50%;
		border: 0;
		background: var(--panel-3);
		color: #fff;
		font-family: var(--font-rounded);
		font-size: 30px;
		font-weight: 400;
		cursor: pointer;
	}
	.pk:active {
		background: #636366;
	}
	.pk.fn {
		background: none;
		color: var(--text-2);
	}
	.sheetfoot {
		margin-top: 18px;
	}
	.moregrid {
		display: grid;
		grid-template-columns: repeat(4, 1fr);
		gap: 16px 8px;
		padding: 6px 0 8px;
	}
	.mk {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		padding: 0;
		border: 0;
		background: none;
		color: var(--text-2);
		font: inherit;
		font-size: 11px;
		cursor: pointer;
	}
	.mk :global(svg) {
		box-sizing: content-box;
		padding: 14px;
		border-radius: 16px;
		background: var(--panel-3);
		color: #fff;
	}
	.mk:active :global(svg) {
		background: #636366;
	}
	.mk.rec :global(svg) {
		color: var(--rec);
	}

	@media (max-width: 980px) {
		.remote {
			grid-template-columns: 1fr;
			max-width: 460px;
		}
		.screen {
			position: static;
		}
	}
	@media (max-width: 860px) {
		.remote {
			padding: calc(10px + env(safe-area-inset-top)) 18px calc(var(--tabbar) + 90px);
			gap: 16px;
		}
		.rc {
			gap: 16px;
		}
		.surface {
			aspect-ratio: 1.12;
		}
	}
</style>
