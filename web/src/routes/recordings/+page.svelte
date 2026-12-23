<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { onMount } from 'svelte';
	import { api, urls } from '#lib/api';
	import { play, toast, toastError } from '#lib/state.svelte';
	import type { Movie, MovieList } from '#lib/types';
	import { fmtBytes, fmtRelDay, fmtTime } from '#lib/util';
	import Modal from '#lib/components/Modal.svelte';
		import { Film, Search, Play, Download, Trash2, ExternalLink, Folder, Tv, LayoutGrid, List } from '@lucide/svelte';
	import { hue } from '#lib/util';

	let data = $state<MovieList | null>(null);
	let q = $state('');
	let sort = $state<'date' | 'name' | 'size'>('date');
	let layout = $state<'grid' | 'list'>((localStorage.getItem('nw.rec.layout') as 'grid' | 'list') ?? 'grid');
	let del = $state<Movie | null>(null);
	const watch = (m: Movie) => play(m.ref, m.title, { live: false, list: [] });

	async function load(dir = '') {
		try {
			data = await api.movies(dir);
		} catch (e) {
			toastError(e);
		}
	}
	onMount(() => load());

	let movies = $derived(
		(data?.movies ?? [])
			.filter((m) => !q || `${m.title} ${m.service} ${m.description}`.toLowerCase().includes(q.toLowerCase()))
			.sort((a, b) => (sort === 'date' ? b.begin - a.begin : sort === 'size' ? b.size - a.size : a.title.localeCompare(b.title, 'de')))
	);
	let total = $derived((data?.movies ?? []).reduce((a, m) => a + m.size, 0));

	async function remove() {
		if (!del) return;
		const m = del;
		del = null;
		try {
			await api.movieDelete(m.ref);
			toast(T('„{name}“ gelöscht', { name: m.title }), 'ok');
			load(data?.directory);
		} catch (e) {
			toastError(e);
		}
	}

	async function playOnTv(m: Movie) {
		try {
			await api.zap(m.ref);
			toast(T('Wiedergabe auf dem TV: {title}', { title: m.title }), 'ok');
		} catch (e) {
			toastError(e);
		}
	}
	$effect(() => localStorage.setItem('nw.rec.layout', layout));
</script>

<div class="page">
	<div class="page-head">
		<div class="grow">
			<h1>{T('Aufnahmen')}</h1>
			<p>{data?.movies.length ?? 0} {T('Aufnahmen ·')} {fmtBytes(total)} · <span class="mono">{data?.directory}</span></p>
		</div>
		<div class="search"><Search size={16} /><input class="input" placeholder={T('Suchen')} bind:value={q} /></div>
		<select class="input" bind:value={sort}>
			<option value="date">{T('Neueste zuerst')}</option>
			<option value="name">{T('Titel A–Z')}</option>
			<option value="size">{T('Größte zuerst')}</option>
		</select>
		<div class="seg">
			<button class:on={layout === 'grid'} onclick={() => (layout = 'grid')} aria-label={T('Kacheln')}><LayoutGrid size={15} /></button>
			<button class:on={layout === 'list'} onclick={() => (layout = 'list')} aria-label={T('Liste')}><List size={15} /></button>
		</div>
	</div>

	{#if data?.folders?.length}
		<div class="row wrap" style="margin-bottom:16px">
			{#each data.folders as f}
				<button class="btn sm" onclick={() => load(f.startsWith('/') ? f : (data?.directory ?? '') + f + '/')}><Folder size={14} /> {f}</button>
			{/each}
		</div>
	{/if}

	<div class:grid={layout === 'grid'} class:list={layout === 'list'}>
		{#each movies as m (m.ref)}
			<article class="panel movie">
				{#if layout === 'grid'}
					<button class="cover" style="--h:{hue(m.service)}" onclick={() => watch(m)}>
						<Film size={30} strokeWidth={1.4} />
						<span class="len">{m.length}</span>
						<span class="playbtn"><Play size={22} fill="currentColor" /></span>
					</button>
				{/if}
				<div class="body">
					<b class="ellipsis title">{m.title}</b>
					<div class="small muted ellipsis">{m.service} · {fmtRelDay(m.begin)} {fmtTime(m.begin)}{layout === 'list' ? ` · ${m.length}` : ''}</div>
					{#if m.description}<div class="tiny dim ellipsis">{m.description}</div>{/if}
				</div>
				<div class="acts">
					<span class="tiny dim">{fmtBytes(m.size)}</span>
					<span class="spacer"></span>
					<button class="btn ghost icon sm" title={T('Im Browser abspielen')} onclick={() => watch(m)}><Play size={15} /></button>
					<button class="btn ghost icon sm" title={T('Auf dem TV abspielen')} onclick={() => playOnTv(m)}><Tv size={15} /></button>
					<a class="btn ghost icon sm" title={T('In VLC öffnen')} href={urls.m3u(m.ref, m.title)}><ExternalLink size={15} /></a>
					<a class="btn ghost icon sm" title={T('Herunterladen')} href={urls.file(m.filename, true)}><Download size={15} /></a>
					<button class="btn ghost icon sm" title={T('Löschen')} onclick={() => (del = m)}><Trash2 size={15} /></button>
				</div>
			</article>
		{:else}
			<div class="panel empty" style="grid-column:1/-1"><Film size={36} strokeWidth={1.4} /> {T('Keine Aufnahmen gefunden.')}</div>
		{/each}
	</div>
</div>

<Modal bind:open={() => !!del, (v) => { if (!v) del = null; }} title={T('Aufnahme löschen?')} width={440}>
	<p class="muted" style="margin:0">„{del?.title}“ ({del ? fmtBytes(del.size) : ''}{T(') wird endgültig gelöscht.')}</p>
	{#snippet footer()}
		<button class="btn" onclick={() => (del = null)}>{T('Abbrechen')}</button>
		<button class="btn danger" onclick={remove}><Trash2 size={15} /> {T('Löschen')}</button>
	{/snippet}
</Modal>

<style>
	.page-head .search {
		width: 240px;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
		gap: 16px;
	}
	.list {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.movie {
		overflow: hidden;
		display: flex;
		flex-direction: column;
	}
	.list .movie {
		flex-direction: row;
		align-items: center;
	}
	.list .body {
		flex: 1;
	}
	.cover {
		position: relative;
		aspect-ratio: 16/9;
		border: 0;
		cursor: pointer;
		display: grid;
		place-items: center;
		color: hsl(var(--h) 60% 80% / 0.5);
		background:
			radial-gradient(circle at 30% 20%, hsl(var(--h) 60% 35% / 0.7), transparent 60%),
			linear-gradient(135deg, hsl(var(--h) 40% 16%), hsl(calc(var(--h) + 60) 40% 10%));
	}
	.len {
		position: absolute;
		right: 10px;
		bottom: 10px;
		font-size: 0.72rem;
		font-weight: 650;
		padding: 2px 7px;
		border-radius: 6px;
		background: rgba(0, 0, 0, 0.6);
		color: white;
	}
	.playbtn {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		color: white;
		opacity: 0;
		background: rgba(0, 0, 0, 0.4);
		transition: opacity 0.2s;
	}
	.cover:hover .playbtn {
		opacity: 1;
	}
	.body {
		padding: 12px 14px 4px;
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}
	.title {
		font-size: 0.98rem;
	}
	.acts {
		display: flex;
		align-items: center;
		gap: 2px;
		padding: 6px 8px 8px 14px;
	}
	@media (max-width: 860px) {
		.page-head .search {
			width: 100%;
		}
	}
</style>
