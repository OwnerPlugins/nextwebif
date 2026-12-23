<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { fmtDateTime } from '#lib/util';
	import { onDestroy, onMount } from 'svelte';
	import { api } from '#lib/api';
	import { toast, toastError } from '#lib/state.svelte';
	import type { PkgJob } from '#lib/types';
	import { Package, Upload, CircleCheck, CircleX, LoaderCircle, RotateCw, ChevronRight } from '@lucide/svelte';

	let dragging = $state(false);
	let reinstall = $state(false);
	let uploading = $state(false);
	let progress = $state(0);
	let job = $state<PkgJob | null>(null);
	let jobs = $state<PkgJob[]>([]);
	let open = $state<string | null>(null);
	let openOut = $state('');
	let input: HTMLInputElement;
	let logEl = $state<HTMLPreElement>();
	let pollT: ReturnType<typeof setTimeout> | undefined;
	let misses = 0;

	onMount(loadJobs);
	onDestroy(() => clearTimeout(pollT));

	async function loadJobs() {
		try {
			jobs = await api.packages.jobs();
			const running = jobs.find((j) => j.state === 'running');
			if (running && !job) follow(running.id);
		} catch {
			/* ignore */
		}
	}

	function pick(files: FileList | null | undefined) {
		const f = files?.[0];
		if (!f) return;
		if (!f.name.toLowerCase().endsWith('.ipk')) {
			toast(T('Bitte eine .ipk-Datei wählen'), 'error');
			return;
		}
		upload(f);
	}

	function upload(f: File) {
		uploading = true;
		progress = 0;
		job = null;
		const xhr = new XMLHttpRequest();
		xhr.open('POST', '/api/packages/install?' + new URLSearchParams({ name: f.name, ...(reinstall ? { reinstall: '1' } : {}) }));
		xhr.setRequestHeader('X-NextWebif', '1');
		xhr.setRequestHeader('Content-Type', 'application/octet-stream');
		xhr.upload.onprogress = (e) => e.lengthComputable && (progress = e.loaded / e.total);
		xhr.onload = () => {
			uploading = false;
			let data: any = {};
			try {
				data = JSON.parse(xhr.responseText);
			} catch {
				/* */
			}
			if (xhr.status !== 200) {
				toast(data.error || T('Upload fehlgeschlagen ({status})', { status: xhr.status }), 'error', 6000);
				return;
			}
			follow(data.id, f.name);
		};
		xhr.onerror = () => {
			uploading = false;
			toast(T('Upload fehlgeschlagen'), 'error');
		};
		xhr.send(f);
		if (input) input.value = '';
	}

	function follow(id: string, file = '') {
		clearTimeout(pollT);
		misses = 0;
		job = { id, file, state: 'running', started: new Date().toISOString(), output: '' };
		poll(id);
	}

	async function poll(id: string) {
		try {
			const j = await api.packages.job(id);
			misses = 0;
			if (job?.id !== id) return;
			job = j;
			requestAnimationFrame(() => logEl && (logEl.scrollTop = logEl.scrollHeight));
			if (j.state === 'running') pollT = setTimeout(() => poll(id), 1000);
			else {
				loadJobs();
				if (j.state === 'ok') toast(T('{name} installiert', { name: j.file }), 'ok');
			}
		} catch {
			// NextWebif restarts itself when it updates itself – keep asking
			if (++misses < 90) pollT = setTimeout(() => poll(id), 1500);
		}
	}

	async function toggle(j: PkgJob) {
		if (open === j.id) {
			open = null;
			return;
		}
		open = j.id;
		openOut = '';
		try {
			openOut = (await api.packages.job(j.id)).output || T('(keine Ausgabe)');
		} catch (e) {
			toastError(e);
		}
	}

	const when = (s: string) => fmtDateTime(s);
	const label = (s: string) => ({ running: T('läuft'), ok: 'installiert', failed: T('Fehler'), unknown: 'unbekannt' })[s] ?? s;
</script>

<section class="panel sec">
	<h2><Package size={18} /> {T('Paket installieren')}</h2>
	<p class="muted small">{T('Eine')} <code>{T('.ipk')}</code>{T('-Datei hochladen, sie wird im Hintergrund mit')} <code>{T('opkg install')}</code> {T('installiert. Abhängigkeiten lädt opkg aus den Feeds des Images.')}</p>

	<button
		class="drop"
		class:drag={dragging}
		disabled={uploading}
		onclick={() => input.click()}
		ondragover={(e) => {
			e.preventDefault();
			dragging = true;
		}}
		ondragleave={() => (dragging = false)}
		ondrop={(e) => {
			e.preventDefault();
			dragging = false;
			pick(e.dataTransfer?.files);
		}}
	>
		{#if uploading}
			<LoaderCircle size={26} class="spin" />
			<b>{T('Wird hochgeladen …')} {Math.round(progress * 100)} %</b>
			<div class="bar"><div style:width="{progress * 100}%"></div></div>
		{:else}
			<Upload size={26} />
			<b>{T('.ipk hierher ziehen oder klicken')}</b>
			<span class="small muted">{T('bis 200 MB')}</span>
		{/if}
	</button>
	<input bind:this={input} type="file" accept=".ipk" hidden onchange={(e) => pick((e.target as HTMLInputElement).files)} />

	<div class="row opt">
		<label class="switch"><input type="checkbox" bind:checked={reinstall} aria-label={T('Neu installieren')} /><span></span></label>
		<span class="small">{T('Neu installieren, auch wenn diese Version schon drauf ist')}</span>
	</div>

	{#if job}
		<div class="job">
			<div class="row head">
				{#if job.state === 'running'}<LoaderCircle size={18} class="spin" />
				{:else if job.state === 'ok'}<CircleCheck size={18} color="var(--ok)" />
				{:else}<CircleX size={18} color="var(--danger)" />{/if}
				<b class="grow ellipsis">{job.file}</b>
				<span class="small muted">{job.state === 'running' ? T('Installation läuft …') : label(job.state)}</span>
			</div>
			<pre bind:this={logEl}>{job.output || T('Warte auf opkg …')}</pre>
			{#if job.state === 'ok'}
				<div class="row wrap foot">
					<span class="small muted grow">{T('Plugins erscheinen meist erst nach einem Neustart der Oberfläche.')}</span>
					<button class="btn primary" onclick={() => api.power(3).then(() => toast(T('GUI wird neu gestartet'), 'ok')).catch(toastError)}><RotateCw size={15} /> {T('GUI neu starten')}</button>
				</div>
			{/if}
		</div>
	{/if}

	{#if jobs.length}
		<h3 class="group">{T('Zuletzt')}</h3>
		<div class="list">
			{#each jobs as j (j.id)}
				<button class="item" onclick={() => toggle(j)}>
					<span class="dot {j.state}"></span>
					<span class="grow ellipsis">{j.file}</span>
					<span class="small muted">{label(j.state)} · {when(j.started)}</span>
					<ChevronRight size={15} class={open === j.id ? 'rot' : ''} />
				</button>
				{#if open === j.id}<pre class="out">{openOut || '…'}</pre>{/if}
			{/each}
		</div>
	{/if}
</section>

<style>
	h2 {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.drop {
		width: 100%;
		margin-top: 14px;
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 6px;
		padding: 28px 16px;
		border: 1.5px dashed var(--line-2);
		border-radius: 14px;
		background: transparent;
		color: inherit;
		font: inherit;
		cursor: pointer;
		transition: background 0.15s, border-color 0.15s;
	}
	.drop:hover,
	.drop.drag {
		background: rgba(10, 132, 255, 0.08);
		border-color: var(--accent);
	}
	.drop:disabled {
		cursor: default;
	}
	.bar {
		width: min(320px, 80%);
		height: 4px;
		border-radius: 2px;
		background: var(--fill-2);
		overflow: hidden;
		margin-top: 4px;
	}
	.bar div {
		height: 100%;
		background: var(--accent);
		transition: width 0.2s;
	}
	.opt {
		gap: 10px;
		margin-top: 12px;
	}
	.job {
		margin-top: 16px;
		border-radius: 12px;
		background: var(--panel-2);
		padding: 12px;
	}
	.head {
		gap: 8px;
		margin-bottom: 8px;
	}
	pre {
		margin: 0;
		max-height: 260px;
		overflow: auto;
		font: 12px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace;
		white-space: pre-wrap;
		word-break: break-word;
		background: #000;
		border-radius: 8px;
		padding: 10px;
		color: #d1d1d6;
	}
	.foot {
		margin-top: 10px;
		gap: 10px;
	}
	.group {
		margin: 20px 0 8px;
	}
	.list {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}
	.item {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 10px 8px;
		border: 0;
		border-radius: 10px;
		background: transparent;
		color: inherit;
		font: inherit;
		text-align: left;
		cursor: pointer;
	}
	.item:hover {
		background: var(--fill);
	}
	.dot {
		width: 8px;
		height: 8px;
		border-radius: 50%;
		flex: none;
		background: var(--text-3);
	}
	.dot.ok {
		background: var(--ok);
	}
	.dot.failed {
		background: var(--danger);
	}
	.dot.running {
		background: var(--accent);
	}
	.out {
		margin: 2px 0 8px 26px;
	}
	:global(.rot) {
		transform: rotate(90deg);
	}
	:global(.spin) {
		animation: pkgspin 0.9s linear infinite;
	}
	@keyframes pkgspin {
		to {
			transform: rotate(360deg);
		}
	}
</style>
