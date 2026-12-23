<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import Picon from './Picon.svelte';
	import { api } from '#lib/api';
	import { clock, live, play, toastError } from '#lib/state.svelte';
	import { fmtTime, progress, remaining } from '#lib/util';
	import { KEY } from '#lib/keys';
	import { Power, Volume2, VolumeX, ChevronUp, ChevronDown, Play, WifiOff } from '@lucide/svelte';

	// Shows what the RECEIVER is doing (not the browser stream).
	let st = $derived(live.status);
	let vol = $state(0);
	let dragging = false;
	$effect(() => {
		if (st && !dragging) vol = st.volume;
	});

	async function act(fn: () => Promise<unknown>) {
		try {
			await fn();
		} catch (e) {
			toastError(e);
		}
	}

	function setVol() {
		dragging = false;
		act(() => api.volume('set' + vol));
	}
</script>

<div class="nowbar">
	{#if !live.online}
		<div class="offline row"><WifiOff size={17} /> <span class="ellipsis small">{live.error || T('Receiver nicht erreichbar')}</span></div>
	{:else if st}
		<a href="/remote" class="now">
			<Picon ref={st.serviceRef} name={st.serviceName} size={30} />
			<div class="grow">
				<div class="row l1">
					{#if st.recording}<span class="dot rec" title={T('Aufnahme läuft')}></span>{/if}
					<b class="ellipsis">{st.standby ? T('Standby') : st.event?.title || st.serviceName}</b>
				</div>
				<div class="ellipsis tiny muted">
					{#if st.standby}{T('Receiver ist im Standby')}{:else}{T('Auf dem TV ·')} {st.serviceName}{#if st.event}<span class="hide-sm"> · {fmtTime(st.event.begin)}–{fmtTime(st.event.begin + st.event.duration)} · {remaining(st.event, clock.now)}</span>{/if}{/if}
				</div>
				{#if st.event && !st.standby}<div class="bar"><i style="width:{progress(st.event, clock.now) * 100}%"></i></div>{/if}
			</div>
		</a>
		<div class="ctl">
			<button class="ib hide-sm" title={T('Programm −')} onclick={() => act(() => api.key(KEY.CHDOWN))}><ChevronDown size={19} /></button>
			<button class="ib hide-sm" title={T('Programm +')} onclick={() => act(() => api.key(KEY.CHUP))}><ChevronUp size={19} /></button>
			<button class="ib" title={T('Hier ansehen')} onclick={() => st && play(st.serviceRef, st.serviceName)}><Play size={18} fill="currentColor" /></button>
			<div class="volume hide-sm">
				<button class="ib" title={T('Stumm')} onclick={() => act(() => api.volume('mute'))}>
					{#if st.muted}<VolumeX size={18} color="var(--warn)" />{:else}<Volume2 size={18} />{/if}
				</button>
				<input type="range" min="0" max="100" step="1" bind:value={vol} oninput={() => (dragging = true)} onchange={setVol} aria-label={T('Lautstärke am TV')} />
			</div>
			<button class="ib power" class:off={st.standby} title={st.standby ? T('Einschalten') : T('Standby')} onclick={() => act(() => api.power(0))}>
				<Power size={18} strokeWidth={2.2} />
			</button>
		</div>
	{:else}
		<div class="dim small" style="padding: 0 18px">{T('Verbinde …')}</div>
	{/if}
</div>

<style>
	.nowbar {
		position: fixed;
		left: var(--sidebar);
		right: 0;
		bottom: 0;
		height: var(--nowbar);
		z-index: 60;
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 0 16px;
		background: rgba(22, 22, 24, 0.82);
		backdrop-filter: blur(30px) saturate(180%);
		-webkit-backdrop-filter: blur(30px) saturate(180%);
		border-top: 0.5px solid var(--line-2);
	}
	.now {
		display: flex;
		align-items: center;
		gap: 11px;
		flex: 1;
		min-width: 0;
		max-width: 560px;
	}
	.l1 {
		gap: 7px;
	}
	.l1 b {
		font-size: 14px;
	}
	.bar {
		margin-top: 5px;
		height: 3px;
	}
	.ctl {
		display: flex;
		align-items: center;
		gap: 2px;
		margin-left: auto;
	}
	.ib {
		width: 36px;
		height: 36px;
		border: 0;
		border-radius: 50%;
		background: none;
		color: var(--text);
		display: grid;
		place-items: center;
		cursor: pointer;
	}
	.ib:hover {
		background: var(--fill-3);
	}
	.ib:active {
		opacity: 0.6;
	}
	.volume {
		display: flex;
		align-items: center;
		gap: 4px;
		margin: 0 6px;
	}
	.volume input {
		width: 110px;
		accent-color: #fff;
	}
	.power {
		color: var(--ok);
	}
	.power.off {
		color: var(--text-2);
	}
	.offline {
		color: var(--warn);
		min-width: 0;
	}
	@media (max-width: 860px) {
		.nowbar {
			left: 8px;
			right: 8px;
			bottom: calc(var(--tabbar) + 8px);
			height: 60px;
			padding: 0 6px 0 10px;
			border-radius: 14px;
			border-top: 0;
			background: var(--material-thick);
		}
		.ib {
			width: 40px;
			height: 40px;
		}
	}
</style>
