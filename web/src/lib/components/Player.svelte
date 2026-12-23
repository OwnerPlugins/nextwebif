<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { onDestroy, tick, untrack } from 'svelte';
	import { urls } from '#lib/api';
	import { closePlayer, live, player, zapStep } from '#lib/state.svelte';
	import Picon from './Picon.svelte';
	import {
		X, Maximize, PictureInPicture2, Volume2, VolumeX, Play, Pause, ChevronLeft, ChevronRight, ExternalLink,
		TriangleAlert, SlidersHorizontal, RotateCw
	} from '@lucide/svelte';

	let { compact = false }: { compact?: boolean } = $props();

	let wrap: HTMLDivElement;
	let video = $state<HTMLVideoElement>();
	let gen = $state(0); // a fresh <video> per stream – Safari mis-handles reused MSE elements
	let engine: any = null;
	let token = 0;
	let phase = $state<'idle' | 'loading' | 'playing' | 'error'>('idle');
	let buffering = $state(false);
	let error = $state('');
	let info = $state('');
	let mode = $state(localStorage.getItem('nw.streamMode') ?? 'auto');
	let autoMode = $state(''); // fallback chosen automatically for the current service
	let audio = $state(0);
	let controls = $state(true);
	let menu = $state(false);
	let osd = $state(false);
	let dragX = $state(0);
	let hideT: ReturnType<typeof setTimeout>;
	let osdT: ReturnType<typeof setTimeout>;
	let watchdog: ReturnType<typeof setInterval> | undefined;
	let lastTime = 0;
	let lastProgress = 0;
	let retries = 0;
	let firstStart = true;
	// playback engine: native HLS (Safari, iPhone, iPad) or mpegts.js over MSE
	let engineSel = $state(localStorage.getItem('nw.engine') ?? 'auto');
	let usingHLS = $state(false);
	let hlsSid = '';
	let sidN = 0;
	const sidBase = Math.random().toString(36).slice(2, 10);

	const apple = (() => {
		const ua = navigator.userAgent;
		if (/iPhone|iPad|iPod/.test(ua)) return true;
		if (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1) return true; // iPadOS
		return /Macintosh/.test(ua) && /Safari\//.test(ua) && !/Chrome|Chromium|Edg|Firefox|OPR/.test(ua);
	})();
	function nativeHLS() {
		return !!document.createElement('video').canPlayType('application/vnd.apple.mpegurl');
	}
	function wantHLS() {
		if (!player.live) return false; // recordings: seekable file via MSE
		if (engineSel === 'hls') return nativeHLS();
		if (engineSel === 'mse') return false;
		return apple && nativeHLS();
	}
	const engines = [
		{ id: 'auto', label: 'Automatisch', hint: 'HLS in Safari und auf iPhone/iPad, sonst MSE' },
		{ id: 'hls', label: 'HLS (nativ)', hint: 'Apple-Wiedergabe, sehr stabil, ~4 s Verzögerung' },
		{ id: 'mse', label: 'MSE (mpegts.js)', hint: 'Geringe Verzögerung, für Chrome/Firefox' }
	];

	const modes = [
		{ id: 'auto', label: 'Automatisch', hint: 'Einstellung von NextWebif, bei Problemen wird gewechselt' },
		{ id: 'direct', label: 'Original', hint: 'Unverändert von der Box, beste Qualität' },
		{ id: 'transcode', label: 'Transcodiert (Box)', hint: 'H.264/AAC vom Hardware-Encoder der Box' },
		{ id: 'ffmpeg', label: 'Ton umwandeln', hint: 'ffmpeg auf der Box wandelt nur den Ton' },
		{ id: 'external', label: 'Externer Dienst', hint: 'ffmpeg-Container im Netzwerk' }
	];

	let index = $derived(player.list.findIndex((s) => s.ref === player.ref));
	let canZap = $derived(player.live && player.list.length > 1);

	function effectiveMode() {
		if (autoMode) return autoMode;
		return mode === 'auto' ? (live.app?.streamMode ?? 'direct') : mode;
	}

	let mpegtsMod: any = null;
	async function lib() {
		return (mpegtsMod ??= (await import('mpegts.js')).default);
	}

	function endHLS() {
		if (!hlsSid) return;
		const sid = hlsSid;
		hlsSid = '';
		fetch(`/api/hls/${sid}`, { method: 'DELETE', headers: { 'X-NextWebif': '1' }, keepalive: true }).catch(() => {});
	}

	function destroy() {
		clearInterval(watchdog);
		watchdog = undefined;
		if (usingHLS && video) {
			video.pause();
			video.removeAttribute('src');
			video.load();
		}
		usingHLS = false;
		endHLS();
		if (engine) {
			const e = engine;
			engine = null;
			try {
				e.pause();
				e.unload();
				e.detachMediaElement();
				e.destroy();
			} catch {
				/* already gone */
			}
		}
	}

	async function start(): Promise<void> {
		const my = ++token;
		destroy();
		error = '';
		info = '';
		buffering = false;
		phase = 'loading';
		gen++;
		await tick();
		if (wantHLS()) return startHLS(my);
		const mpegts = await lib();
		if (my !== token || !video) return;

		const feat = mpegts.getFeatureList();
		if (!feat.mseLivePlayback && !feat.msePlayback) {
			phase = 'error';
			error = T('Dieser Browser kann den Stream nicht abspielen. Öffne ihn in VLC.');
			return;
		}
		const m = effectiveMode();
		const url = new URL(urls.stream(player.ref, m, audio), location.href).toString();
		const e = mpegts.createPlayer(
			{ type: 'mpegts', isLive: player.live, url },
			{
				enableWorker: true,
				lazyLoad: false,
				// change playbackRate instead of seeking – seeking makes Safari drop the picture
				liveSync: player.live,
				liveSyncMaxLatency: 6,
				liveSyncTargetLatency: 3,
				liveSyncPlaybackRate: 1.05,
				autoCleanupSourceBuffer: true,
				autoCleanupMaxBackwardDuration: 30,
				autoCleanupMinBackwardDuration: 15
			}
		);
		engine = e;
		e.attachMediaElement(video);
		e.on(mpegts.Events.ERROR, (type: string, detail: string, data: any) => {
			if (my !== token) return;
			onError(`${type} ${detail} ${data?.msg ?? ''}`, String(data?.msg ?? detail ?? type));
		});
		e.on(mpegts.Events.MEDIA_INFO, (mi: any) => {
			const p = [];
			if (mi.videoCodec) p.push(mi.videoCodec.split('.')[0].replace('avc1', 'H.264').replace(/hvc1|hev1/, 'HEVC'));
			if (mi.width) p.push(`${mi.height}p`);
			if (mi.audioCodec) p.push(mi.audioCodec.replace('mp4a.40.2', 'AAC').replace('mp4a.40.5', 'HE-AAC').replace('mp4a.69', 'MP3').replace('mp4a.6B', 'MP2').replace('ac-3', 'AC3'));
			info = p.join(' · ') + (player.live ? T(' · MSE') : '');
		});
		e.load();
		try {
			await e.play();
		} catch {
			// autoplay with sound blocked → start muted (the user can unmute)
			if (my !== token || !video) return;
			player.muted = true;
			video.muted = true;
			try {
				await e.play();
			} catch {
				/* needs a tap */
			}
		}
		lastProgress = performance.now();
		lastTime = 0;
		watchdog = setInterval(() => check(my), 1000);
	}

	async function startHLS(my: number): Promise<void> {
		const m = effectiveMode();
		hlsSid = `${sidBase}-${++sidN}`;
		const src = urls.hls(hlsSid, player.ref, m, audio);
		// the first playlist request waits until two segments are ready – doing it
		// here gives a clear error message instead of an opaque MediaError
		try {
			const r = await fetch(src, { cache: 'no-store' });
			if (my !== token) return;
			if (!r.ok) {
				const t = (await r.text()).trim();
				return onError(`Network ${r.status} ${t}`, t || `HTTP ${r.status}`);
			}
		} catch (err) {
			if (my !== token) return;
			return onError('Network', String(err));
		}
		if (my !== token || !video) return;
		usingHLS = true;
		const v = video;
		v.onerror = () => {
			if (my !== token) return;
			const c = v.error?.code ?? 0;
			// 3 = decode, 4 = format not supported
			onError(c >= 3 ? `MediaError decode ${c}` : `Network media ${c}`, v.error?.message || T('Wiedergabefehler'));
		};
		v.onloadedmetadata = () => {
			if (my === token && v.videoHeight) info = `${v.videoHeight}p · HLS`;
		};
		v.src = src;
		try {
			await v.play();
		} catch {
			if (my !== token) return;
			player.muted = true;
			v.muted = true;
			try {
				await v.play();
			} catch {
				/* needs a tap */
			}
		}
		lastProgress = performance.now();
		lastTime = 0;
		watchdog = setInterval(() => check(my), 1000);
	}

	function onError(all: string, msg: string): void | Promise<void> {
		const m = effectiveMode();
		const codec = /codec|unsupported|MediaMSE|MediaError|decode/i.test(all);
		// automatic fallback: original stream fails (MP2/AC3 audio, HEVC …) → box transcoder → ffmpeg
		if (codec && mode === 'auto') {
			if (m === 'direct' && live.app?.transcoding) {
				autoMode = 'transcode';
				return start();
			}
			if ((m === 'direct' || m === 'transcode') && live.app?.ffmpeg && !live.app?.mock) {
				autoMode = 'ffmpeg';
				return start();
			}
		}
		if (!codec && retries < 2 && phase === 'playing') {
			retries++;
			return start();
		}
		phase = 'error';
		error = codec
			? T('Der Browser kann ein Format dieses Senders nicht abspielen (oft MP2/AC3-Ton oder HEVC). Wähle „Transcodiert“ oder „Ton umwandeln“.')
			: /HttpStatusCodeInvalid|Exception|Network|Early-EOF/i.test(all)
				? T('Stream nicht erreichbar. Ist ein Tuner frei?')
				: msg;
	}

	// Detect a stalled picture and recover: jump into the buffered range (Safari
	// sometimes sits before it), restart after a longer stall.
	function check(my: number) {
		if (my !== token || !video || player.paused) return;
		const v = video;
		const now = performance.now();
		if (v.currentTime !== lastTime) {
			lastTime = v.currentTime;
			lastProgress = now;
			if (phase !== 'playing' && v.readyState >= 3) phase = 'playing';
			buffering = false;
			return;
		}
		const stalled = now - lastProgress;
		// MSE only: if playback sits outside the buffered range (a gap after a
		// discontinuity), jump in once. Never seek inside the buffer – Safari
		// and Chrome briefly drop the picture on every seek.
		if (!usingHLS && stalled > 2500 && v.buffered.length) {
			const end = v.buffered.end(v.buffered.length - 1);
			const startB = v.buffered.start(0);
			let inside = false;
			for (let i = 0; i < v.buffered.length; i++) {
				if (v.currentTime >= v.buffered.start(i) - 0.1 && v.currentTime <= v.buffered.end(i)) inside = true;
			}
			if (!inside && end - startB > 1) {
				v.currentTime = Math.max(startB, end - 2);
				v.play().catch(() => {});
				lastProgress = now;
			}
		}
		if (stalled > 1500 && phase === 'playing') buffering = true;
		if (stalled > 15000 && retries < 3) {
			retries++;
			start();
		}
	}

	function stop() {
		token++;
		destroy();
		closePlayer();
	}

	function togglePause() {
		player.paused = !player.paused;
	}

	// pausing a live stream stops it (frees the tuner); resuming jumps back to live
	let pausedInit = true;
	$effect(() => {
		const p = player.paused;
		untrack(() => {
			if (pausedInit) {
				pausedInit = false;
				return;
			}
			if (p) {
				token++;
				video?.pause();
				destroy();
				controls = true;
			} else if (!engine && player.ref) start();
		});
	});

	function setEngine(e: string) {
		engineSel = e;
		localStorage.setItem('nw.engine', e);
		menu = false;
		start();
	}

	function setMode(m: string) {
		mode = m;
		autoMode = '';
		localStorage.setItem('nw.streamMode', m);
		menu = false;
		start();
	}

	function fullscreen() {
		const v = video as any;
		if (document.fullscreenElement) document.exitFullscreen();
		else if (wrap.requestFullscreen) wrap.requestFullscreen().catch(() => v?.webkitEnterFullscreen?.());
		else v?.webkitEnterFullscreen?.();
	}

	async function pip() {
		try {
			if (document.pictureInPictureElement) await document.exitPictureInPicture();
			else await video?.requestPictureInPicture();
		} catch {
			/* unsupported */
		}
	}

	function poke() {
		controls = true;
		clearTimeout(hideT);
		hideT = setTimeout(() => {
			if (!menu && phase === 'playing' && !player.paused) controls = false;
		}, 3200);
	}

	// ---- touch: tap toggles controls, horizontal swipe zaps, double tap = fullscreen ----
	let sx = 0, sy = 0, st = 0, swiping = false, lastTap = 0;
	function down(e: PointerEvent) {
		if (compact) return;
		if ((e.target as HTMLElement).closest('button, a, input, .menu')) return;
		sx = e.clientX;
		sy = e.clientY;
		st = performance.now();
		swiping = true;
	}
	function move(e: PointerEvent) {
		if (e.pointerType === 'mouse') poke();
		if (!swiping || !canZap) return;
		const dx = e.clientX - sx;
		if (Math.abs(dx) > Math.abs(e.clientY - sy)) dragX = dx * 0.35;
	}
	function up(e: PointerEvent) {
		if (!swiping) return;
		swiping = false;
		const dx = e.clientX - sx;
		const dy = e.clientY - sy;
		dragX = 0;
		if (canZap && Math.abs(dx) > 60 && Math.abs(dx) > Math.abs(dy) * 1.4) {
			zapStep(dx < 0 ? 1 : -1);
			return;
		}
		if (Math.hypot(dx, dy) < 10 && performance.now() - st < 350) {
			const now = performance.now();
			if (now - lastTap < 300) {
				fullscreen();
				lastTap = 0;
				return;
			}
			lastTap = now;
			if (e.pointerType === 'mouse') poke();
			else if (controls) {
				controls = false;
				menu = false;
			} else poke();
		}
	}

	// restart only when the service changes
	$effect(() => {
		const r = player.ref;
		untrack(() => {
			if (!r) return;
			autoMode = '';
			retries = 0;
			if (!firstStart) {
				osd = true;
				clearTimeout(osdT);
				osdT = setTimeout(() => (osd = false), 2600);
			}
			firstStart = false;
			start();
			poke();
		});
	});
	$effect(() => {
		if (video) {
			video.muted = player.muted;
			video.volume = player.volume;
		}
	});
	onDestroy(() => {
		token++;
		destroy();
		clearTimeout(hideT);
		clearTimeout(osdT);
	});

	function keys(e: KeyboardEvent) {
		if (compact) return;
		const t = e.target as HTMLElement;
		if (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT') return;
		if (e.key === 'f') fullscreen();
		else if (e.key === 'm') player.muted = !player.muted;
	}
</script>

<svelte:window onkeydown={keys} />

<div
	class="player"
	class:compact
	class:hidectl={!controls && phase === 'playing'}
	bind:this={wrap}
	onpointerdown={down}
	onpointermove={move}
	onpointerup={up}
	onpointercancel={() => ((swiping = false), (dragX = 0))}
	role="presentation"
>
	{#key gen}
		<!-- svelte-ignore a11y_media_has_caption -->
		<video
			bind:this={video}
			playsinline
			style:transform={dragX ? `translateX(${dragX}px)` : null}
			onplaying={() => {
				phase = 'playing';
				buffering = false;
				retries = 0;
			}}
		></video>
	{/key}

	{#if phase === 'loading' && !compact}
		<div class="center loading">
			<div class="spinner"></div>
			<span>{player.name}</span>
		</div>
	{:else if phase === 'loading' || buffering}
		<div class="buffer"><div class="spinner sm"></div></div>
	{/if}

	{#if phase === 'error'}
		<div class="center err">
			<TriangleAlert size={compact ? 18 : 28} />
			{#if !compact}
				<p>{error}</p>
				<div class="row wrap" style="justify-content:center">
					<button class="btn sm" onclick={() => start()}><RotateCw size={14} /> {T('Erneut')}</button>
					{#if live.app?.transcoding && effectiveMode() !== 'transcode'}<button class="btn sm primary" onclick={() => setMode('transcode')}>{T('Transcodiert')}</button>{/if}
					<a class="btn sm" href={urls.m3u(player.ref, player.name)}><ExternalLink size={14} /> VLC</a>
				</div>
			{/if}
		</div>
	{/if}

	{#if osd && !compact}
		<div class="osd">
			{#if index >= 0}<span class="num">{index + 1}</span>{/if}
			<Picon ref={player.ref} name={player.name} size={26} />
			<b class="ellipsis">{player.name}</b>
		</div>
	{/if}

	{#if !compact}
		<div class="chrome" class:show={controls || phase !== 'playing'}>
			<div class="top">
				<button class="glass round" onclick={stop} aria-label={T('Schließen')}><X size={18} strokeWidth={2.4} /></button>
				<button class="glass round hide-sm" onclick={pip} aria-label={T('Bild-in-Bild')}><PictureInPicture2 size={17} /></button>
				<span class="spacer"></span>
				<div class="glass pill vol">
					<button onclick={() => (player.muted = !player.muted)} aria-label={T('Ton')}>
						{#if player.muted}<VolumeX size={17} />{:else}<Volume2 size={17} />{/if}
					</button>
					<input class="hide-sm" type="range" min="0" max="1" step="0.05" bind:value={player.volume} oninput={() => (player.muted = false)} aria-label={T('Lautstärke')} />
				</div>
			</div>

			<div class="mid">
				{#if canZap}<button class="glass round big" onclick={() => zapStep(-1)} aria-label={T('Vorheriger Sender')}><ChevronLeft size={26} strokeWidth={2.2} /></button>{/if}
				<button class="glass round huge" onclick={togglePause} aria-label={player.paused ? T('Abspielen') : T('Pause')}>
					{#if player.paused}<Play size={30} fill="currentColor" />{:else}<Pause size={28} fill="currentColor" />{/if}
				</button>
				{#if canZap}<button class="glass round big" onclick={() => zapStep(1)} aria-label={T('Nächster Sender')}><ChevronRight size={26} strokeWidth={2.2} /></button>{/if}
			</div>

			<div class="bottom">
				<div class="grow meta">
					<div class="row" style="gap:7px">
						{#if player.live}<span class="livebadge">LIVE</span>{/if}
						<b class="ellipsis">{player.name}</b>
					</div>
					{#if info}<span class="tiny">{info}{autoMode ? ' · ' + (autoMode === 'transcode' ? T('transcodiert') : T('Ton umgewandelt')) : ''}</span>{/if}
				</div>
				<div class="menuwrap">
					<button class="glass round" onclick={() => (menu = !menu)} aria-label={T('Stream-Optionen')}><SlidersHorizontal size={17} /></button>
					{#if menu}
						<div class="menu">
							<div class="mh">{T('Stream')}</div>
							{#each modes as m}
								{#if m.id !== 'transcode' || live.app?.transcoding}
									<button class:on={mode === m.id} onclick={() => setMode(m.id)}>
										<span class="ck">{mode === m.id ? '✓' : ''}</span>
										<span><b>{T(m.label)}</b><small>{T(m.hint)}</small></span>
									</button>
								{/if}
							{/each}
							{#if player.live}
								<div class="mh">{T('Wiedergabe')}</div>
								{#each engines as en}
									{#if en.id !== 'hls' || nativeHLS()}
										<button class:on={engineSel === en.id} onclick={() => setEngine(en.id)}>
											<span class="ck">{engineSel === en.id ? '✓' : ''}</span>
											<span><b>{T(en.label)}</b><small>{T(en.hint)}</small></span>
										</button>
									{/if}
								{/each}
							{/if}
							<div class="mh">{T('Tonspur')}</div>
							<div class="tracks">
								{#each [0, 1, 2, 3] as a}
									<button class:on={audio === a} onclick={() => { audio = a; menu = false; if (effectiveMode() === 'direct' && live.app?.ffmpeg) setMode('ffmpeg'); else start(); }}>{a + 1}</button>
								{/each}
							</div>
							<a class="ext" href={urls.m3u(player.ref, player.name)}><ExternalLink size={14} /> {T('In VLC / Infuse öffnen')}</a>
						</div>
					{/if}
				</div>
				<button class="glass round" onclick={fullscreen} aria-label={T('Vollbild')}><Maximize size={17} /></button>
			</div>
		</div>
	{/if}
</div>

<style>
	.player {
		position: absolute;
		inset: 0;
		background: #000;
		overflow: hidden;
		touch-action: pan-y;
		user-select: none;
		-webkit-user-select: none;
		border-radius: inherit;
	}
	video {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		object-fit: contain;
		background: #000;
		transition: transform 0.25s cubic-bezier(0.2, 0.8, 0.2, 1);
	}
	.hidectl {
		cursor: none;
	}

	.center {
		position: absolute;
		inset: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 12px;
		padding: 20px;
		text-align: center;
		color: rgba(255, 255, 255, 0.85);
		pointer-events: none;
	}
	.center.loading span {
		font-size: 15px;
		font-weight: 600;
	}
	.err {
		background: rgba(0, 0, 0, 0.7);
		pointer-events: auto;
	}
	.err :global(svg) {
		color: var(--warn);
	}
	.err p {
		max-width: 420px;
		margin: 0;
		font-size: 14px;
	}
	.buffer {
		position: absolute;
		right: 12px;
		bottom: 12px;
		pointer-events: none;
	}
	.compact .buffer {
		inset: 0;
		display: grid;
		place-items: center;
	}

	.spinner {
		width: 30px;
		height: 30px;
		border-radius: 50%;
		border: 2.5px solid rgba(255, 255, 255, 0.22);
		border-top-color: #fff;
		animation: spin 0.8s linear infinite;
	}
	.spinner.sm {
		width: 18px;
		height: 18px;
		border-width: 2px;
	}
	@keyframes spin {
		to {
			rotate: 360deg;
		}
	}

	.osd {
		position: absolute;
		left: 14px;
		top: 14px;
		display: flex;
		align-items: center;
		gap: 10px;
		max-width: calc(100% - 28px);
		padding: 7px 14px 7px 8px;
		border-radius: 14px;
		background: rgba(30, 30, 32, 0.72);
		backdrop-filter: blur(24px) saturate(180%);
		-webkit-backdrop-filter: blur(24px) saturate(180%);
		animation: osdin 0.3s cubic-bezier(0.2, 0.8, 0.2, 1);
		pointer-events: none;
		z-index: 3;
	}
	.osd .num {
		font-family: var(--font-rounded);
		font-weight: 700;
		font-size: 20px;
		min-width: 22px;
		text-align: center;
	}
	@keyframes osdin {
		from {
			opacity: 0;
			transform: translateY(-6px);
		}
	}

	/* chrome: Apple-style floating controls over a soft scrim */
	.chrome {
		position: absolute;
		inset: 0;
		display: flex;
		flex-direction: column;
		justify-content: space-between;
		padding: 12px;
		background: linear-gradient(180deg, rgba(0, 0, 0, 0.45) 0%, transparent 28%, transparent 62%, rgba(0, 0, 0, 0.6) 100%);
		opacity: 0;
		transition: opacity 0.25s;
		pointer-events: none;
		z-index: 2;
	}
	.chrome.show {
		opacity: 1;
	}
	.chrome.show > * {
		pointer-events: auto;
	}
	.top,
	.bottom {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.mid {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: clamp(18px, 6vw, 48px);
		pointer-events: none !important;
	}
	.mid > * {
		pointer-events: auto;
	}
	.glass {
		border: 0;
		color: #fff;
		background: rgba(45, 45, 48, 0.55);
		backdrop-filter: blur(20px) saturate(180%);
		-webkit-backdrop-filter: blur(20px) saturate(180%);
		cursor: pointer;
		display: grid;
		place-items: center;
		transition:
			transform 0.12s,
			background 0.15s;
	}
	.glass:hover {
		background: rgba(70, 70, 74, 0.6);
	}
	.glass:active {
		transform: scale(0.92);
	}
	.round {
		width: 36px;
		height: 36px;
		border-radius: 50%;
	}
	.round.big {
		width: 48px;
		height: 48px;
	}
	.round.huge {
		width: 62px;
		height: 62px;
	}
	.pill {
		display: flex;
		align-items: center;
		gap: 4px;
		height: 36px;
		padding: 0 10px 0 4px;
		border-radius: 18px;
	}
	.pill button {
		border: 0;
		background: none;
		color: #fff;
		width: 30px;
		height: 30px;
		display: grid;
		place-items: center;
		cursor: pointer;
	}
	.pill input {
		width: 90px;
		accent-color: #fff;
	}
	.meta {
		display: flex;
		flex-direction: column;
		gap: 1px;
		color: #fff;
		text-shadow: 0 1px 8px rgba(0, 0, 0, 0.5);
		min-width: 0;
		padding-left: 4px;
	}
	.meta b {
		font-size: 15px;
	}
	.meta .tiny {
		color: rgba(255, 255, 255, 0.7);
	}
	.livebadge {
		flex: none;
		font-size: 10px;
		font-weight: 800;
		letter-spacing: 0.04em;
		padding: 2px 5px;
		border-radius: 4px;
		background: var(--rec);
		color: #fff;
	}
	.menuwrap {
		position: relative;
	}
	.menu {
		position: absolute;
		right: 0;
		bottom: 46px;
		width: 280px;
		max-height: 70vh;
		overflow: auto;
		padding: 6px;
		border-radius: 14px;
		background: rgba(40, 40, 42, 0.86);
		backdrop-filter: blur(30px) saturate(180%);
		-webkit-backdrop-filter: blur(30px) saturate(180%);
		box-shadow: var(--shadow-float);
		z-index: 5;
	}
	.mh {
		padding: 8px 10px 4px;
		font-size: 12px;
		color: var(--text-2);
	}
	.menu > button {
		display: flex;
		gap: 6px;
		width: 100%;
		padding: 7px 10px 7px 4px;
		border: 0;
		border-radius: 8px;
		background: none;
		color: #fff;
		font: inherit;
		font-size: 14px;
		text-align: left;
		cursor: pointer;
	}
	.menu > button:hover {
		background: var(--accent);
	}
	.menu > button span:last-child {
		display: flex;
		flex-direction: column;
	}
	.menu small {
		color: var(--text-2);
		font-size: 12px;
	}
	.menu > button:hover small {
		color: rgba(255, 255, 255, 0.8);
	}
	.ck {
		width: 16px;
		flex: none;
		text-align: center;
		font-weight: 700;
	}
	.tracks {
		display: flex;
		gap: 6px;
		padding: 2px 10px 8px;
	}
	.tracks button {
		flex: 1;
		height: 30px;
		border: 0;
		border-radius: 8px;
		background: var(--fill-2);
		color: #fff;
		font: inherit;
		font-weight: 600;
		cursor: pointer;
	}
	.tracks button.on {
		background: var(--accent);
	}
	.ext {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 9px 10px;
		border-top: 0.5px solid var(--line-2);
		font-size: 14px;
		color: var(--accent-text);
	}

	@media (max-width: 600px) {
		.chrome {
			padding: 8px;
		}
		.round.huge {
			width: 54px;
			height: 54px;
		}
	}
</style>
