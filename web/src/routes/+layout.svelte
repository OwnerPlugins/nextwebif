<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import '../app.css';
	import { onMount, type Snippet } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api } from '#lib/api';
	import { auth, closePlayer, connectEvents, live, player, toastError, webuiUrl } from '#lib/state.svelte';
	import NowBar from '#lib/components/NowBar.svelte';
	import { setLanguage } from '#lib/i18n/index.svelte';
	import Player from '#lib/components/Player.svelte';
	import Toasts from '#lib/components/Toasts.svelte';
	import {
		House, Tv, CalendarDays, Gamepad2, ListOrdered, AlarmClock, Film, Settings, Ellipsis, Lock, Play, Pause, X, Maximize2, KeyRound, Globe, Server, ExternalLink
	} from '@lucide/svelte';
	onMount(() => {
	  import('#lib/auto-translate.js');
	});
	let { children }: { children: Snippet } = $props();

	const nav = [
		{ href: '/', label: 'Übersicht', short: 'Übersicht', icon: House, main: true, section: 'tv' },
		{ href: '/tv', label: 'Live-TV', short: 'Live-TV', icon: Tv, main: true, section: 'tv' },
		{ href: '/epg', label: 'Programm', short: 'Programm', icon: CalendarDays, main: true, section: 'tv' },
		{ href: '/remote', label: 'Fernbedienung', short: 'Remote', icon: Gamepad2, main: true, section: 'tv' },
		{ href: '/timers', label: 'Timer', short: 'Timer', icon: AlarmClock, section: 'lib' },
		{ href: '/recordings', label: 'Aufnahmen', short: 'Aufnahmen', icon: Film, section: 'lib' },
		{ href: '/bouquets', label: 'Bouquets', short: 'Bouquets', icon: ListOrdered, section: 'admin' },
		{ href: '/settings', label: 'Einstellungen', short: 'Einstellungen', icon: Settings, section: 'admin' }
	];
	const sections = [
		{ id: 'tv', title: '' },
		{ id: 'lib', title: 'Mediathek' },
		{ id: 'admin', title: 'Verwaltung' }
	];

	let ready = $state(false);
	let i18nReady = false;
	let password = $state('');
	let more = $state(false);

	const active = (href: string) => (href === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(href));
	let onTv = $derived(page.url.pathname.startsWith('/tv'));
	let onRemote = $derived(page.url.pathname.startsWith('/remote'));
	let docked = $derived(!!player.dock);
	let mini = $derived(player.open && !docked);

	async function boot() {
		try {
			// language first, so that setup and login are translated too
			if (!i18nReady) {
				const a = await api.app().catch(() => null);
				await setLanguage(a?.language ?? 'auto');
				i18nReady = true;
			}
			const s = await api.session();
			if (s.setupRequired) {
				auth.setup = true;
				return;
			}
			auth.setup = false;
			if (s.authRequired && !s.authenticated) {
				auth.needed = true;
				return;
			}
			auth.needed = false;
			live.app = await api.app();
			connectEvents();
			ready = true;
			api.webuis().then((w) => (live.webuis = w)).catch(() => {});
		} catch (e) {
			toastError(e);
		}
	}

	let pw2 = $state('');
	let openMode = $state(false);
	async function setup(e: SubmitEvent) {
		e.preventDefault();
		if (!openMode && password !== pw2) {
			toastError(new Error(T('Die Passwörter stimmen nicht überein')));
			return;
		}
		try {
			await api.setup(openMode ? '' : password, openMode);
			password = pw2 = '';
			await boot();
		} catch (err) {
			toastError(err);
		}
	}

	async function login(e: SubmitEvent) {
		e.preventDefault();
		try {
			await api.login(password);
			password = '';
			await boot();
		} catch (err) {
			toastError(err);
		}
	}

	onMount(boot);
	$effect(() => {
		page.url.pathname;
		more = false;
	});

	let floatStyle = $derived(
		player.dock ? `left:${player.dock.x}px;top:${player.dock.y}px;width:${player.dock.w}px;height:${player.dock.h}px` : ''
	);
	let nowEvent = $derived(live.status?.serviceRef === player.ref ? live.status?.event : undefined);
</script>

{#if auth.setup}
	<div class="login">
		<form onsubmit={setup}>
			<img class="appicon big" src="/favicon.svg" alt="" />
			<h1>{T('Willkommen bei NextWebif')}</h1>
			<p class="muted">{T('Lege ein Passwort fest. Ohne Passwort kann jedes Gerät in deinem Netzwerk den Receiver steuern und Senderlisten ändern.')}</p>
			{#if !openMode}
				<div class="search">
					<Lock size={15} />
					<!-- svelte-ignore a11y_autofocus -->
					<input class="input" type="password" autocomplete="new-password" placeholder={T('Passwort (mind. 6 Zeichen)')} bind:value={password} autofocus />
				</div>
				<div class="search">
					<Lock size={15} />
					<input class="input" type="password" autocomplete="new-password" placeholder={T('Passwort wiederholen')} bind:value={pw2} />
				</div>
				<button class="btn primary" type="submit" disabled={password.length < 6}>{T('Weiter')}</button>
				<button class="btn ghost" type="button" onclick={() => (openMode = true)}>{T('Ohne Passwort verwenden …')}</button>
			{:else}
				<p class="warnbox small">{T('Nur in einem vertrauenswürdigen Heimnetz empfehlenswert. Leite Port 8090 niemals ins Internet weiter. Ein Passwort kannst du später in den Einstellungen festlegen.')}</p>
				<button class="btn primary" type="submit">{T('Ohne Passwort fortfahren')}</button>
				<button class="btn ghost" type="button" onclick={() => (openMode = false)}>{T('Doch ein Passwort festlegen')}</button>
			{/if}
		</form>
	</div>
{:else if auth.needed}
	<div class="login">
		<form onsubmit={login}>
			<img class="appicon big" src="/favicon.svg" alt="" />
			<h1>NextWebif</h1>
			<p class="muted">{T('Gib das Passwort ein, um den Receiver zu steuern.')}</p>
			<div class="search">
				<Lock size={15} />
				<!-- svelte-ignore a11y_autofocus -->
				<input class="input" type="password" placeholder={T('Passwort')} bind:value={password} autofocus />
			</div>
			<button class="btn primary" type="submit">{T('Anmelden')}</button>
		</form>
	</div>
{:else}
	<aside class="sidebar">
		<a href="/" class="brand">
			<img class="appicon" src="/favicon.svg" alt="" />
			<div class="grow">
				<b>NextWebif</b>
				<div class="tiny dim ellipsis">{live.app?.mock ? T('Demo') : 'Vu+ · OpenATV'}</div>
			</div>
		</a>
		{#each sections as sec}
			<nav>
				{#if sec.title}<div class="navhead">{T(sec.title)}</div>{/if}
				{#each nav.filter((n) => n.section === sec.id) as n}
					<a href={n.href} class:active={active(n.href)}>
						<n.icon size={17} strokeWidth={1.9} />
						<span>{T(n.label)}</span>
					</a>
				{/each}
			</nav>
		{/each}
		{#if live.webuis.length}
			<nav>
				<div class="navhead">{T('Auf der Box')}</div>
				{#each live.webuis as u (u.id)}
					{@const Icon = /cam|gbox/i.test(u.process) ? KeyRound : u.name === 'OpenWebif' ? Globe : Server}
					<a href={webuiUrl(u)} target="_blank" rel="noopener" title="{u.name} – Port {u.port}">
						<Icon size={17} strokeWidth={1.9} />
						<span class="grow ellipsis">{u.name}</span>
						<ExternalLink size={13} class="ext" />
					</a>
				{/each}
			</nav>
		{/if}
		<div class="foot">
			<span class="dot" class:off={!live.online}></span>
			<span class="small muted">{live.online ? T('Verbunden') : T('Keine Verbindung')}</span>
			<span class="spacer"></span>
			<span class="tiny dim">{live.app?.version ?? ''}</span>
		</div>
	</aside>

	<main class:ontv={onTv}>
		{#if ready}{@render children()}{/if}
	</main>

	<!-- the one and only browser player -->
	{#if player.open && player.ref}
		<div class="pf" class:docked class:mini style={floatStyle}>
			<div class="pvid">
				<Player compact={mini} />
			</div>
			{#if mini}
				<button class="pmeta" onclick={() => goto('/tv')}>
					<b class="ellipsis">{player.name}</b>
					<span class="ellipsis small muted">{nowEvent?.title ?? (player.live ? T('Live') : T('Aufnahme'))}</span>
				</button>
				<div class="pbtns">
					<button class="pb" onclick={() => (player.paused = !player.paused)} aria-label={player.paused ? T('Abspielen') : T('Pause')}>
						{#if player.paused}<Play size={20} fill="currentColor" />{:else}<Pause size={20} fill="currentColor" />{/if}
					</button>
					<button class="pb hide-sm" onclick={() => goto('/tv')} aria-label={T('Groß anzeigen')}><Maximize2 size={17} /></button>
					<button class="pb" onclick={closePlayer} aria-label={T('Schließen')}><X size={20} /></button>
				</div>
			{/if}
		</div>
	{/if}

	<div class="nowbar-wrap" class:hidden-sm={onTv || onRemote || mini}>
		<NowBar />
	</div>

	<nav class="tabbar">
		{#each nav.filter((n) => n.main) as n}
			<a href={n.href} class:active={active(n.href)}><n.icon size={23} strokeWidth={active(n.href) ? 2.2 : 1.8} /><span>{T(n.short)}</span></a>
		{/each}
		<button class:active={more || nav.some((n) => !n.main && active(n.href))} onclick={() => (more = !more)}><Ellipsis size={23} /><span>{T('Mehr')}</span></button>
	</nav>
	{#if more}
		<button class="scrim" onclick={() => (more = false)} aria-label={T('Schließen')}></button>
		<div class="more">
			{#each nav.filter((n) => !n.main) as n}
				<a href={n.href} class:active={active(n.href)}><n.icon size={20} /> <span class="grow">{T(n.label)}</span></a>
			{/each}
		</div>
	{/if}
{/if}

<Toasts />

<style>
	.sidebar {
		position: fixed;
		left: 0;
		top: 0;
		bottom: 0;
		width: var(--sidebar);
		padding: 18px 10px 12px;
		display: flex;
		flex-direction: column;
		gap: 4px;
		background: #121214;
		border-right: 0.5px solid var(--line-2);
		z-index: 50;
		overflow-y: auto;
	}
	.brand {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 0 8px 14px;
	}
	.brand b {
		font-size: 14px;
	}
	.appicon {
		width: 30px;
		height: 30px;
		border-radius: 7px;
		display: block;
		flex: none;
	}
	.appicon.big {
		width: 64px;
		height: 64px;
		border-radius: 15px;
	}
	.sidebar nav {
		display: flex;
		flex-direction: column;
		gap: 1px;
	}
	.navhead {
		font-size: 11px;
		font-weight: 600;
		color: var(--text-3);
		padding: 14px 10px 5px;
	}
	.sidebar nav a {
		display: flex;
		align-items: center;
		gap: 9px;
		height: 30px;
		padding: 0 10px;
		border-radius: 7px;
		color: var(--text);
		font-size: 13.5px;
		font-weight: 500;
	}
	.sidebar nav a :global(svg) {
		color: var(--accent-text);
	}
	.sidebar nav a :global(.ext) {
		opacity: 0.45;
		width: 13px;
		height: 13px;
	}
	.sidebar nav a:hover {
		background: var(--fill-4);
	}
	.sidebar nav a.active {
		background: var(--fill-2);
	}
	.foot {
		margin-top: auto;
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 10px;
	}
	main {
		margin-left: var(--sidebar);
		min-height: 100dvh;
	}
	.tabbar,
	.more,
	.scrim {
		display: none;
	}

	/* ---------- floating player ---------- */
	.pf {
		position: fixed;
		z-index: 40;
		background: #000;
		overflow: hidden;
	}
	.pf.docked {
		border-radius: 14px;
	}
	.pvid {
		position: absolute;
		inset: 0;
		border-radius: inherit;
		overflow: hidden;
	}
	.pf.mini {
		right: 20px;
		bottom: calc(var(--nowbar) + 16px);
		width: 340px;
		aspect-ratio: 16 / 9;
		border-radius: 12px;
		box-shadow: var(--shadow-float);
		z-index: 65;
		animation: pop 0.35s cubic-bezier(0.2, 0.8, 0.2, 1);
	}
	@keyframes pop {
		from {
			transform: scale(0.9);
			opacity: 0;
		}
	}
	.pmeta {
		position: absolute;
		left: 0;
		right: 0;
		bottom: 0;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		padding: 30px 12px 10px;
		border: 0;
		background: linear-gradient(transparent, rgba(0, 0, 0, 0.75));
		color: #fff;
		font: inherit;
		text-align: left;
		cursor: pointer;
		opacity: 0;
		transition: opacity 0.2s;
	}
	.pbtns {
		position: absolute;
		top: 8px;
		right: 8px;
		display: flex;
		gap: 6px;
		opacity: 0;
		transition: opacity 0.2s;
	}
	.pf.mini:hover .pmeta,
	.pf.mini:hover .pbtns {
		opacity: 1;
	}
	.pb {
		width: 32px;
		height: 32px;
		border: 0;
		border-radius: 50%;
		display: grid;
		place-items: center;
		color: #fff;
		background: rgba(45, 45, 48, 0.6);
		backdrop-filter: blur(20px);
		-webkit-backdrop-filter: blur(20px);
		cursor: pointer;
	}

	.login {
		min-height: 100dvh;
		display: grid;
		place-items: center;
		padding: 20px;
	}
	.login form {
		width: min(340px, 100%);
		display: flex;
		flex-direction: column;
		gap: 14px;
		align-items: stretch;
		text-align: center;
	}
	.login .appicon {
		margin: 0 auto 6px;
	}
	.login p {
		margin: -6px 0 8px;
		font-size: 14px;
	}
	.login .warnbox {
		margin: 0;
		padding: 12px 14px;
		border-radius: 12px;
		background: rgba(255, 159, 10, 0.12);
		color: var(--warn);
		text-align: left;
	}

	@media (max-width: 860px) {
		.sidebar {
			display: none;
		}
		main {
			margin-left: 0;
		}
		.nowbar-wrap.hidden-sm {
			display: none;
		}
		.pf.docked {
			border-radius: 0;
		}

		/* Apple Music-style mini player above the tab bar */
		.pf.mini {
			left: 8px;
			right: 8px;
			bottom: calc(var(--tabbar) + 8px);
			width: auto;
			height: 60px;
			aspect-ratio: auto;
			border-radius: 14px;
			background: var(--material-thick);
			backdrop-filter: blur(30px) saturate(180%);
			-webkit-backdrop-filter: blur(30px) saturate(180%);
			display: flex;
			align-items: center;
			gap: 10px;
			padding: 0 6px;
			overflow: hidden;
		}
		.pf.mini .pvid {
			position: relative;
			inset: auto;
			width: 86px;
			height: 48px;
			flex: none;
			border-radius: 8px;
			background: #000;
		}
		.pf.mini .pmeta {
			position: static;
			flex: 1;
			min-width: 0;
			padding: 0;
			background: none;
			opacity: 1;
			gap: 1px;
		}
		.pf.mini .pmeta b {
			font-size: 15px;
			max-width: 100%;
		}
		.pf.mini .pmeta span {
			max-width: 100%;
		}
		.pf.mini .pbtns {
			position: static;
			opacity: 1;
			gap: 0;
		}
		.pf.mini .pb {
			width: 40px;
			height: 40px;
			background: none;
			backdrop-filter: none;
		}

		/* iOS tab bar */
		.tabbar {
			display: flex;
			flex-direction: row;
			position: fixed;
			left: 0;
			right: 0;
			bottom: 0;
			z-index: 70;
			height: var(--tabbar);
			padding: 0 4px env(safe-area-inset-bottom);
			background: rgba(22, 22, 24, 0.86);
			backdrop-filter: blur(30px) saturate(180%);
			-webkit-backdrop-filter: blur(30px) saturate(180%);
			border-top: 0.5px solid var(--line-2);
			gap: 0;
		}
		.tabbar a,
		.tabbar button {
			flex: 1;
			display: flex;
			flex-direction: column;
			align-items: center;
			justify-content: center;
			gap: 2px;
			height: 50px;
			padding: 0;
			border: 0;
			background: none;
			font: inherit;
			font-size: 10px;
			font-weight: 500;
			letter-spacing: 0;
			color: rgba(235, 235, 245, 0.55);
		}
		.tabbar a.active,
		.tabbar button.active {
			color: var(--accent);
		}
		.scrim {
			display: block;
			position: fixed;
			inset: 0;
			z-index: 75;
			border: 0;
			background: rgba(0, 0, 0, 0.35);
		}
		.more {
			display: flex;
			flex-direction: column;
			position: fixed;
			right: 10px;
			bottom: calc(var(--tabbar) + 8px);
			z-index: 80;
			min-width: 230px;
			border-radius: 14px;
			overflow: hidden;
			background: rgba(40, 40, 42, 0.92);
			backdrop-filter: blur(30px) saturate(180%);
			-webkit-backdrop-filter: blur(30px) saturate(180%);
			box-shadow: var(--shadow-float);
			animation: pop 0.25s cubic-bezier(0.2, 0.8, 0.2, 1);
			transform-origin: bottom right;
		}
		.more a {
			display: flex;
			align-items: center;
			gap: 12px;
			padding: 13px 16px;
			font-size: 16px;
		}
		.more a + a {
			border-top: 0.5px solid var(--line-2);
		}
		.more a :global(svg) {
			color: var(--accent);
		}
	}
</style>
