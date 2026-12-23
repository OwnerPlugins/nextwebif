<script lang="ts">
	import { T } from '#lib/i18n/index.svelte';
	import { onMount } from 'svelte';
	import { api, urls } from '#lib/api';
	import { live, toast, toastError } from '#lib/state.svelte';
	import type { BackupInfo, BqEntry, BqSummary, CatalogService } from '#lib/types';
	import { fmtBytes, fmtDateTime, uid } from '#lib/util';
	import { sortable } from '#lib/sortable';
	import Picon from '#lib/components/Picon.svelte';
	import Modal from '#lib/components/Modal.svelte';
	import {
		Tv, Radio, Plus, GripVertical, EyeOff, Eye, Trash2, Pencil, Save, Undo2, Redo2, Search, Bookmark, ArrowUpAZ,
		CopyX, ArrowUp, ArrowDown, FolderInput, Copy, Archive, Download, Upload, RefreshCw, TriangleAlert, Lock, Check, X,
		ListPlus, RotateCcw, Filter, CheckSquare, Square
	} from '@lucide/svelte';

	// ---------- bouquet list ----------
	let radio = $state(false);
	let lists = $state<{ tv: BqSummary[]; radio: BqSummary[] }>({ tv: [], radio: [] });
	let side = $derived(radio ? lists.radio : lists.tv);
	let unavailable = $state('');

	// ---------- current bouquet ----------
	let file = $state('');
	let name = $state('');
	let entries = $state<BqEntry[]>([]);
	let saved = $state('');
	let dirty = $derived(JSON.stringify({ name, e: strip(entries) }) !== saved);
	let selected = $state<Set<string>>(new Set());
	let filter = $state('');
	let saving = $state(false);
	let editing = $state<string | null>(null);
	let editText = $state('');
	let history: string[] = [];
	let future: string[] = [];
	let canUndo = $state(false);
	let canRedo = $state(false);

	// ---------- catalog ----------
	let catalog = $state<CatalogService[]>([]);
	let cq = $state('');
	let cKind = $state<'tv' | 'radio' | 'all'>('tv');
	let cSat = $state('');
	let cHD = $state(false);
	let cFTA = $state(false);
	let cUnused = $state(false);
	let cLimit = $state(150);
	let cSel = $state<Set<string>>(new Set());

	// ---------- dialogs ----------
	let pendingFile = $state<string | null>(null);
	let newOpen = $state(false);
	let newName = $state('');
	let renameFile = $state<BqSummary | null>(null);
	let renameText = $state('');
	let deleteFile = $state<BqSummary | null>(null);
	let target = $state<{ mode: 'move' | 'copy' } | null>(null);
	let backupsOpen = $state(false);
	let backups = $state<BackupInfo[]>([]);
	let tab = $state<'list' | 'edit' | 'catalog'>('edit'); // mobile

	function strip(e: BqEntry[]) {
		return e.map(({ type, ref, name, custom }) => ({ type, ref, name, custom }));
	}

	async function loadLists() {
		try {
			lists = await api.bq.list();
			unavailable = '';
		} catch (e: any) {
			unavailable = e.message;
		}
	}

	async function open(f: string) {
		if (!f) return;
		try {
			const b = await api.bq.get(f);
			file = b.file;
			name = b.name;
			entries = b.entries.map((e) => ({ ...e, uid: uid() }));
			saved = JSON.stringify({ name, e: strip(entries) });
			selected = new Set();
			history = [];
			future = [];
			canUndo = canRedo = false;
			filter = '';
			tab = 'edit';
		} catch (e) {
			toastError(e);
		}
	}

	function choose(f: string) {
		if (f === file) return;
		if (dirty) pendingFile = f;
		else open(f);
	}

	// snapshot before every change for undo
	function snap() {
		history.push(JSON.stringify({ name, entries }));
		if (history.length > 80) history.shift();
		future = [];
		canUndo = true;
		canRedo = false;
	}
	function undo() {
		const s = history.pop();
		if (!s) return;
		future.push(JSON.stringify({ name, entries }));
		({ name, entries } = JSON.parse(s));
		canUndo = history.length > 0;
		canRedo = true;
	}
	function redo() {
		const s = future.pop();
		if (!s) return;
		history.push(JSON.stringify({ name, entries }));
		({ name, entries } = JSON.parse(s));
		canRedo = future.length > 0;
		canUndo = true;
	}

	async function save() {
		if (!file || saving) return;
		saving = true;
		try {
			await api.bq.save(file, name, entries);
			saved = JSON.stringify({ name, e: strip(entries) });
			toast(T('„{name}“ gespeichert', { name }) + (live.app?.mock ? '' : ' – ' + T('Receiver lädt die Senderliste neu')), 'ok');
			await loadLists();
			catalog = await api.bq.catalog();
		} catch (e) {
			toastError(e);
		} finally {
			saving = false;
		}
	}

	// ---------- list operations ----------
	let visible = $derived(
		filter.trim()
			? entries.filter((e) => e.name.toLowerCase().includes(filter.toLowerCase()) || e.provider?.toLowerCase().includes(filter.toLowerCase()))
			: entries
	);
	let serviceCount = $derived(entries.filter((e) => e.type !== 'marker' && e.type !== 'spacer').length);
	let dupes = $derived.by(() => {
		const seen = new Set<string>();
		const d = new Set<string>();
		for (const e of entries) {
			if (e.type !== 'service') continue;
			if (seen.has(e.ref)) d.add(e.ref);
			seen.add(e.ref);
		}
		return d;
	});
	let inBouquet = $derived(new Set(entries.map((e) => e.ref)));
	let positions = $derived.by(() => {
		const m = new Map<string, number>();
		let n = 0;
		for (const e of entries) if (e.type !== 'marker' && e.type !== 'spacer') m.set(e.uid!, ++n);
		return m;
	});

	function move(from: number, to: number) {
		snap();
		const [x] = entries.splice(from, 1);
		entries.splice(to, 0, x);
	}

	function catToEntry(c: CatalogService): BqEntry {
		return { type: 'service', ref: c.ref, name: c.name, provider: c.provider, orbital: c.orbital, quality: c.quality, crypted: c.crypted, uid: uid() };
	}

	function addServices(refs: string[], at?: number) {
		const items = refs
			.map((r) => catalog.find((c) => c.ref === r))
			.filter((c): c is CatalogService => !!c)
			.map(catToEntry);
		if (!items.length) return;
		snap();
		const pos = at ?? (selected.size ? Math.max(...[...selected].map((u) => entries.findIndex((e) => e.uid === u))) + 1 : entries.length);
		entries.splice(pos, 0, ...items);
		const dup = items.filter((i) => entries.filter((e) => e.ref === i.ref).length > 1).length;
		toast(T('{n} Sender hinzugefügt', { n: items.length }) + (dup ? ' ' + T('({n} doppelt)', { n: dup }) : ''), dup ? 'info' : 'ok', 2000);
	}

	function addMarker() {
		snap();
		const m: BqEntry = { type: 'marker', ref: '1:64:0:0:0:0:0:0:0:0::Neuer Abschnitt', name: T('Neuer Abschnitt'), uid: uid() };
		const pos = selected.size ? Math.min(...[...selected].map((u) => entries.findIndex((e) => e.uid === u))) : 0;
		entries.splice(pos, 0, m);
		startEdit(m);
	}

	function removeSelected() {
		if (!selected.size) return;
		snap();
		const n = selected.size;
		entries = entries.filter((e) => !selected.has(e.uid!));
		selected = new Set();
		toast(T('{n} Einträge entfernt', { n }), 'info', 2000);
	}

	function removeOne(e: BqEntry) {
		snap();
		entries = entries.filter((x) => x.uid !== e.uid);
		selected.delete(e.uid!);
		selected = new Set(selected);
	}

	function shift(dir: -1 | 1) {
		if (!selected.size) return;
		snap();
		const idx = entries.map((e, i) => (selected.has(e.uid!) ? i : -1)).filter((i) => i >= 0);
		if (dir === -1) {
			for (const i of idx) if (i > 0 && !selected.has(entries[i - 1].uid!)) [entries[i - 1], entries[i]] = [entries[i], entries[i - 1]];
		} else {
			for (const i of idx.reverse()) if (i < entries.length - 1 && !selected.has(entries[i + 1].uid!)) [entries[i + 1], entries[i]] = [entries[i], entries[i + 1]];
		}
	}

	function dedupe() {
		const seen = new Set<string>();
		const before = entries.length;
		snap();
		entries = entries.filter((e) => {
			if (e.type !== 'service') return true;
			if (seen.has(e.ref)) return false;
			seen.add(e.ref);
			return true;
		});
		toast(T('{n} Duplikate entfernt', { n: before - entries.length }), 'ok', 2500);
	}

	function sortSections(by: 'name' | 'provider' | 'quality') {
		snap();
		const q = { uhd: 0, hd: 1, sd: 2, '': 3 } as Record<string, number>;
		const cmp = (a: BqEntry, b: BqEntry) =>
			by === 'provider'
				? (a.provider ?? '').localeCompare(b.provider ?? '', 'de') || a.name.localeCompare(b.name, 'de')
				: by === 'quality'
					? (q[a.quality ?? ''] ?? 3) - (q[b.quality ?? ''] ?? 3) || a.name.localeCompare(b.name, 'de')
					: a.name.localeCompare(b.name, 'de', { numeric: true });
		const out: BqEntry[] = [];
		let chunk: BqEntry[] = [];
		const flush = () => {
			out.push(...chunk.sort(cmp));
			chunk = [];
		};
		for (const e of entries) {
			if (e.type === 'marker' || e.type === 'spacer') {
				flush();
				out.push(e);
			} else chunk.push(e);
		}
		flush();
		entries = out;
		sortOpen = false;
	}
	let sortOpen = $state(false);

	function toggleSel(e: BqEntry, ev: MouseEvent) {
		const s = new Set(selected);
		if (ev.shiftKey && lastClicked) {
			const a = visible.findIndex((x) => x.uid === lastClicked);
			const b = visible.findIndex((x) => x.uid === e.uid);
			for (let i = Math.min(a, b); i <= Math.max(a, b); i++) s.add(visible[i].uid!);
		} else if (s.has(e.uid!)) s.delete(e.uid!);
		else s.add(e.uid!);
		lastClicked = e.uid!;
		selected = s;
	}
	let lastClicked = '';

	function startEdit(e: BqEntry) {
		editing = e.uid!;
		editText = e.name;
	}
	function commitEdit(e: BqEntry) {
		const t = editText.trim();
		editing = null;
		if (!t || t === e.name) return;
		snap();
		e.name = t;
		if (e.type === 'marker') e.ref = `1:64:0:0:0:0:0:0:0:0::${t}`;
		else e.custom = true;
	}
	function resetName(e: BqEntry) {
		const c = catalog.find((x) => x.ref === e.ref);
		snap();
		e.custom = false;
		if (c) e.name = c.name;
	}

	// move/copy selection into another bouquet
	async function transfer(dest: BqSummary) {
		const mode = target!.mode;
		target = null;
		try {
			const b = await api.bq.get(dest.file);
			const items = entries.filter((e) => selected.has(e.uid!));
			await api.bq.save(dest.file, b.name, [...b.entries, ...items]);
			if (mode === 'move') {
				snap();
				entries = entries.filter((e) => !selected.has(e.uid!));
				selected = new Set();
				await api.bq.save(file, name, entries);
				saved = JSON.stringify({ name, e: strip(entries) });
			}
			toast(T(mode === 'move' ? '{n} Sender nach „{name}“ verschoben' : '{n} Sender nach „{name}“ kopiert', { n: items.length, name: dest.name }), 'ok');
			loadLists();
		} catch (e) {
			toastError(e);
		}
	}

	// ---------- bouquet management ----------
	async function createBouquet() {
		try {
			const r = await api.bq.create(newName.trim(), radio);
			newOpen = false;
			newName = '';
			await loadLists();
			open(r.file);
		} catch (e) {
			toastError(e);
		}
	}

	async function doRename() {
		if (!renameFile) return;
		const f = renameFile;
		renameFile = null;
		try {
			if (f.file === file) {
				snap();
				name = renameText.trim();
				await save();
			} else {
				const b = await api.bq.get(f.file);
				await api.bq.save(f.file, renameText.trim(), b.entries);
				await loadLists();
			}
		} catch (e) {
			toastError(e);
		}
	}

	async function doDelete() {
		if (!deleteFile) return;
		const f = deleteFile;
		deleteFile = null;
		try {
			await api.bq.remove(f.file);
			toast(T('„{name}“ gelöscht (Backup vorhanden)', { name: f.name }), 'ok');
			await loadLists();
			if (f.file === file) {
				file = '';
				entries = [];
				saved = JSON.stringify({ name: '', e: [] });
				name = '';
				if (side[0]) open(side[0].file);
			}
		} catch (e) {
			toastError(e);
		}
	}

	async function toggleHidden(b: BqSummary) {
		try {
			await api.bq.hidden(b.file, !b.hidden);
			await loadLists();
		} catch (e) {
			toastError(e);
		}
	}

	async function reorderBouquets(from: number, to: number) {
		const arr = [...side];
		const [x] = arr.splice(from, 1);
		arr.splice(to, 0, x);
		if (radio) lists.radio = arr;
		else lists.tv = arr;
		try {
			await api.bq.order(radio, arr.map((b) => b.file));
			toast(T('Reihenfolge gespeichert'), 'ok', 1500);
		} catch (e) {
			toastError(e);
			loadLists();
		}
	}

	// ---------- backups ----------
	async function openBackups() {
		backupsOpen = true;
		try {
			backups = await api.bq.backups();
		} catch (e) {
			toastError(e);
		}
	}
	async function createBackup() {
		try {
			const r = await api.bq.backup('manuell');
			toast(T('Backup erstellt: {name}', { name: r.name }), 'ok');
			backups = await api.bq.backups();
		} catch (e) {
			toastError(e);
		}
	}
	async function restore(b: BackupInfo) {
		try {
			const r = await api.bq.restore(b.name);
			toast(T('{n} Dateien wiederhergestellt', { n: r.files }), 'ok');
			backupsOpen = false;
			await reloadAll();
		} catch (e) {
			toastError(e);
		}
	}
	async function removeBackup(b: BackupInfo) {
		try {
			await api.bq.deleteBackup(b.name);
			backups = await api.bq.backups();
		} catch (e) {
			toastError(e);
		}
	}
	let importInput = $state<HTMLInputElement>();
	async function importArchive(ev: Event) {
		const f = (ev.target as HTMLInputElement).files?.[0];
		if (!f) return;
		try {
			const r = await api.bq.importFile(f);
			toast(T('{n} Dateien importiert (vorher wurde ein Backup erstellt)', { n: r.files }), 'ok');
			await reloadAll();
		} catch (e) {
			toastError(e);
		}
		if (importInput) importInput.value = "";
	}
	async function reloadReceiver() {
		try {
			await api.bq.reload();
			toast(T('Receiver hat die Senderlisten neu geladen'), 'ok');
		} catch (e) {
			toastError(e);
		}
	}

	async function reloadAll() {
		await loadLists();
		catalog = await api.bq.catalog();
		const f = file || side[0]?.file;
		if (f) await open(f);
	}

	// ---------- catalog ----------
	let sats = $derived([...new Set(catalog.map((c) => c.orbital).filter(Boolean))].sort());
	let cFiltered = $derived.by(() => {
		const q = cq.trim().toLowerCase();
		return catalog.filter(
			(c) =>
				(cKind === 'all' || c.kind === cKind) &&
				(!cSat || c.orbital === cSat) &&
				(!cHD || c.quality === 'hd' || c.quality === 'uhd') &&
				(!cFTA || !c.crypted) &&
				(!cUnused || !c.bouquets?.length) &&
				(!q || c.name.toLowerCase().includes(q) || c.provider.toLowerCase().includes(q))
		);
	});
	$effect(() => {
		cq; cKind; cSat; cHD; cFTA; cUnused;
		cLimit = 150;
	});
	$effect(() => {
		cKind = radio ? 'radio' : 'tv';
	});

	function toggleCat(ref: string) {
		const s = new Set(cSel);
		if (s.has(ref)) s.delete(ref);
		else s.add(ref);
		cSel = s;
	}

	function onkey(e: KeyboardEvent) {
		const t = e.target as HTMLElement;
		const typing = t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT';
		const mod = e.metaKey || e.ctrlKey;
		if (mod && e.key === 's') {
			e.preventDefault();
			save();
		} else if (typing) return;
		else if (mod && e.key === 'z' && !e.shiftKey) {
			e.preventDefault();
			undo();
		} else if (mod && (e.key === 'y' || (e.key === 'z' && e.shiftKey))) {
			e.preventDefault();
			redo();
		} else if (mod && e.key === 'a') {
			e.preventDefault();
			selected = new Set(visible.map((x) => x.uid!));
		} else if (e.key === 'Delete' || e.key === 'Backspace') {
			e.preventDefault();
			removeSelected();
		} else if (e.altKey && e.key === 'ArrowUp') {
			e.preventDefault();
			shift(-1);
		} else if (e.altKey && e.key === 'ArrowDown') {
			e.preventDefault();
			shift(1);
		} else if (e.key === 'Escape') selected = new Set();
	}

	onMount(async () => {
		await loadLists();
		if (unavailable) return;
		api.bq.catalog().then((c) => (catalog = c)).catch(toastError);
		const f = side[0]?.file;
		if (f) open(f);
	});

	$effect(() => {
		const fn = (e: BeforeUnloadEvent) => {
			if (dirty) e.preventDefault();
		};
		window.addEventListener('beforeunload', fn);
		return () => window.removeEventListener('beforeunload', fn);
	});
</script>

<svelte:window onkeydown={onkey} />

<div class="page bq">
	<div class="page-head">
		<div class="grow">
			<h1>{T('Bouquet-Editor')}</h1>
			<p>{T('Senderlisten direkt auf dem Receiver bearbeiten · Drag & Drop, Mehrfachauswahl, Undo')}</p>
		</div>
		{#if !unavailable}
			<div class="row wrap">
				<button class="btn" onclick={openBackups}><Archive size={16} /> {T('Backups')}</button>
				<a class="btn" href={urls.export()}><Download size={16} /> {T('Export')}</a>
				<button class="btn" onclick={() => importInput?.click()}><Upload size={16} /> {T('Import')}</button>
				<input type="file" accept=".tar.gz,.tgz,application/gzip" hidden bind:this={importInput} onchange={importArchive} />
				<button class="btn" onclick={reloadReceiver} title={T('enigma2 lädt lamedb und Bouquets neu')}><RefreshCw size={16} /> {T('Auf Receiver neu laden')}</button>
			</div>
		{/if}
	</div>

	{#if unavailable}
		<div class="panel empty">
			<TriangleAlert size={36} />
			<h2>{T('Bouquet-Editor nicht verfügbar')}</h2>
			<p class="muted" style="max-width:520px">{unavailable}</p>
		</div>
	{:else}
		<div class="seg show-sm mtabs">
			<button class:on={tab === 'list'} onclick={() => (tab = 'list')}>{T('Bouquets')}</button>
			<button class:on={tab === 'edit'} onclick={() => (tab = 'edit')}>{T('Inhalt')}</button>
			<button class:on={tab === 'catalog'} onclick={() => (tab = 'catalog')}>{T('Alle Sender')}</button>
		</div>

		<div class="cols" data-tab={tab}>
			<!-- ============ BOUQUETS ============ -->
			<aside class="panel blist">
				<div class="pad">
					<div class="seg full">
						<button class:on={!radio} onclick={() => (radio = false)}><Tv size={15} /> TV <span class="dim">{lists.tv.length}</span></button>
						<button class:on={radio} onclick={() => (radio = true)}><Radio size={15} /> {T('Radio')} <span class="dim">{lists.radio.length}</span></button>
					</div>
				</div>
				<div class="bitems" use:sortable={{ handle: '.grip', onMove: reorderBouquets }}>
					{#each side as b (b.file)}
						<div class="bitem" data-sortable class:active={b.file === file} class:hidden={b.hidden}>
							<span class="grip"><GripVertical size={15} /></span>
							<button class="bname" onclick={() => choose(b.file)}>
								<span class="ellipsis">{b.name}</span>
								<span class="tiny dim">{b.count} {T('Sender')}</span>
							</button>
							<div class="bact">
								<button class="btn ghost icon sm" title={T('Umbenennen')} onclick={() => { renameFile = b; renameText = b.name; }}><Pencil size={14} /></button>
								<button class="btn ghost icon sm" title={b.hidden ? T('Einblenden') : T('Ausblenden')} onclick={() => toggleHidden(b)}>
									{#if b.hidden}<EyeOff size={14} />{:else}<Eye size={14} />{/if}
								</button>
								<button class="btn ghost icon sm" title={T('Löschen')} onclick={() => (deleteFile = b)}><Trash2 size={14} /></button>
							</div>
						</div>
					{/each}
				</div>
				<div class="pad">
					<button class="btn full" onclick={() => (newOpen = true)}><Plus size={16} /> {T('Neues Bouquet')}</button>
				</div>
			</aside>

			<!-- ============ EDITOR ============ -->
			<section class="panel editor">
				{#if file}
					<div class="ehead">
						<input class="title-input" bind:value={name} onfocus={snap} aria-label={T('Name des Bouquets')} />
						<span class="chip">{serviceCount} {T('Sender')}</span>
						{#if dupes.size}<span class="chip warn" title={T('Doppelte Sender')}><CopyX size={12} /> {dupes.size}</span>{/if}
						<span class="spacer"></span>
						<button class="btn icon sm" disabled={!canUndo} onclick={undo} title={T('Rückgängig (Strg+Z)')}><Undo2 size={16} /></button>
						<button class="btn icon sm" disabled={!canRedo} onclick={redo} title={T('Wiederholen (Strg+Y)')}><Redo2 size={16} /></button>
						<button class="btn primary sm save" disabled={!dirty || saving} onclick={save} title={T('Speichern (Strg+S)')}>
							<Save size={15} /> {saving ? T('Speichere …') : dirty ? T('Speichern') : T('Gespeichert')}
						</button>
					</div>
					<div class="etools">
						<div class="search grow">
							<Search size={15} />
							<input class="input sm" placeholder={T('In diesem Bouquet filtern')} bind:value={filter} />
						</div>
						<button class="btn sm" onclick={addMarker}><Bookmark size={15} /> {T('Abschnitt')}</button>
						<div class="pop">
							<button class="btn sm" onclick={() => (sortOpen = !sortOpen)}><ArrowUpAZ size={15} /> {T('Sortieren')}</button>
							{#if sortOpen}
								<div class="menu panel">
									<button onclick={() => sortSections('name')}>{T('Nach Name (A–Z)')}</button>
									<button onclick={() => sortSections('provider')}>{T('Nach Anbieter')}</button>
									<button onclick={() => sortSections('quality')}>{T('UHD/HD zuerst')}</button>
									<div class="tiny dim" style="padding:6px 10px">{T('Abschnitte bleiben erhalten.')}</div>
								</div>
							{/if}
						</div>
						{#if dupes.size}<button class="btn sm" onclick={dedupe}><CopyX size={15} /> {T('Duplikate entfernen')}</button>{/if}
					</div>

					{#if selected.size}
						<div class="selbar">
							<b>{selected.size} {T('ausgewählt')}</b>
							<button class="btn sm ghost" onclick={() => shift(-1)} title={T('Nach oben (Alt+↑)')}><ArrowUp size={15} /></button>
							<button class="btn sm ghost" onclick={() => shift(1)} title={T('Nach unten (Alt+↓)')}><ArrowDown size={15} /></button>
							<button class="btn sm ghost" onclick={() => (target = { mode: 'move' })}><FolderInput size={15} /> {T('Verschieben')}</button>
							<button class="btn sm ghost" onclick={() => (target = { mode: 'copy' })}><Copy size={15} /> {T('Kopieren')}</button>
							<span class="spacer"></span>
							<button class="btn sm danger" onclick={removeSelected}><Trash2 size={15} /> {T('Entfernen')}</button>
							<button class="btn sm ghost icon" onclick={() => (selected = new Set())}><X size={15} /></button>
						</div>
					{/if}

					<div
						class="entries"
						use:sortable={{
							handle: '.grip',
							group: { name: 'bq', put: true, pull: false },
							disabled: !!filter,
							onMove: move,
							onAdd: (el, i) => {
								const refs = el.dataset.refs ? JSON.parse(el.dataset.refs) : [el.dataset.ref];
								addServices(refs, i);
							}
						}}
					>
						{#each visible as e (e.uid)}
							<div class="entry" data-sortable class:marker={e.type === 'marker'} class:sel={selected.has(e.uid!)} class:missing={e.missing} class:dupe={dupes.has(e.ref)}>
								<span class="grip"><GripVertical size={15} /></span>
								<button class="cb" onclick={(ev) => toggleSel(e, ev)}>{#if selected.has(e.uid!)}<CheckSquare size={16} />{:else}<Square size={16} />{/if}</button>
								{#if e.type === 'marker'}
									<Bookmark size={15} />
									{#if editing === e.uid}
										<!-- svelte-ignore a11y_autofocus -->
										<input class="input sm grow" bind:value={editText} autofocus onblur={() => commitEdit(e)} onkeydown={(k) => { if (k.key === 'Enter') commitEdit(e); if (k.key === 'Escape') editing = null; }} />
									{:else}
										<button class="mname grow ellipsis" ondblclick={() => startEdit(e)}>{e.name || '—'}</button>
									{/if}
								{:else}
									<span class="pos tiny dim">{positions.get(e.uid!)}</span>
									<Picon ref={e.ref} name={e.name} size={26} />
									<div class="grow">
										{#if editing === e.uid}
											<!-- svelte-ignore a11y_autofocus -->
											<input class="input sm" style="width:100%" bind:value={editText} autofocus onblur={() => commitEdit(e)} onkeydown={(k) => { if (k.key === 'Enter') commitEdit(e); if (k.key === 'Escape') editing = null; }} />
										{:else}
											<button class="ename ellipsis" ondblclick={() => startEdit(e)} onclick={(ev) => toggleSel(e, ev)}>
												{e.name}{#if e.custom}<span class="custom" title={T('Eigener Name')}> ✎</span>{/if}
											</button>
											<div class="tiny dim ellipsis">
												{#if e.type === 'stream'}{T('IPTV-Stream')}{:else if e.missing}<span style="color:var(--warn)">{T('Nicht in lamedb gefunden')}</span>{:else}{e.provider} · {e.orbital}{/if}
											</div>
										{/if}
									</div>
									<div class="chips hide-sm">
										{#if e.quality === 'uhd'}<span class="chip uhd">UHD</span>{:else if e.quality === 'hd'}<span class="chip hd">HD</span>{/if}
										{#if e.crypted}<span class="chip crypt"><Lock size={10} /></span>{/if}
										{#if dupes.has(e.ref)}<span class="chip warn">{T('doppelt')}</span>{/if}
									</div>
								{/if}
								<div class="eact">
									<button class="btn ghost icon sm" onclick={() => startEdit(e)} title={T('Umbenennen')}><Pencil size={14} /></button>
									{#if e.custom}<button class="btn ghost icon sm" onclick={() => resetName(e)} title={T('Originalnamen wiederherstellen')}><RotateCcw size={14} /></button>{/if}
									<button class="btn ghost icon sm" onclick={() => removeOne(e)} title={T('Entfernen')}><Trash2 size={14} /></button>
								</div>
							</div>
						{:else}
							<div class="empty">
								<ListPlus size={34} strokeWidth={1.5} />
								<div>{filter ? T('Kein Treffer.') : T('Dieses Bouquet ist leer. Ziehe Sender aus der rechten Liste hierher oder klicke auf +.')}</div>
							</div>
						{/each}
					</div>
					<div class="efoot tiny dim hide-sm">
						{T('Ziehen am')} <GripVertical size={11} /> {T('sortiert · Doppelklick benennt um ·')} <kbd>{T('Shift')}</kbd>{T('-Klick wählt Bereiche ·')} <kbd>{T('Entf')}</kbd> {T('entfernt ·')} <kbd>{T('Alt')}</kbd>+<kbd>↑↓</kbd> {T('verschiebt ·')} <kbd>{T('Strg')}</kbd>+<kbd>S</kbd> {T('speichert')}
					</div>
				{:else}
					<div class="empty">{T('Wähle links ein Bouquet.')}</div>
				{/if}
			</section>

			<!-- ============ CATALOG ============ -->
			<aside class="panel catalog">
				<div class="pad col" style="gap:8px">
					<div class="row">
						<h3 class="grow">{T('Alle Sender')}</h3>
						<span class="tiny dim">{cFiltered.length} / {catalog.length}</span>
					</div>
					<div class="search">
						<Search size={15} />
						<input class="input sm" placeholder={T('Name oder Anbieter')} bind:value={cq} />
					</div>
					<div class="row">
						<select class="input sm grow" bind:value={cKind}>
							<option value="tv">TV</option>
							<option value="radio">{T('Radio')}</option>
							<option value="all">{T('Alle Typen')}</option>
						</select>
						<select class="input sm grow" bind:value={cSat}>
							<option value="">{T('Alle Satelliten')}</option>
							{#each sats as s}<option value={s}>{s}</option>{/each}
						</select>
					</div>
					<div class="row wrap filters">
						<button class="btn sm" class:active={cHD} onclick={() => (cHD = !cHD)}>HD/UHD</button>
						<button class="btn sm" class:active={cFTA} onclick={() => (cFTA = !cFTA)}>{T('Free-TV')}</button>
						<button class="btn sm" class:active={cUnused} onclick={() => (cUnused = !cUnused)} title={T('Sender, die in keinem Bouquet sind')}><Filter size={13} /> {T('Unbenutzt')}</button>
					</div>
				</div>
				{#if cSel.size}
					<div class="selbar cat">
						<b>{cSel.size}</b>
						<button class="btn sm primary" onclick={() => { addServices([...cSel]); cSel = new Set(); }} disabled={!file}><Plus size={14} /> {T('Hinzufügen')}</button>
						<span class="spacer"></span>
						<button class="btn sm ghost icon" onclick={() => (cSel = new Set())}><X size={15} /></button>
					</div>
				{/if}
				<div class="clist" use:sortable={{ group: { name: 'bq', pull: 'clone', put: false }, sort: false, handle: '.grip' }}>
					{#each cFiltered.slice(0, cLimit) as c (c.ref)}
						<div class="crow" data-sortable data-ref={c.ref} data-refs={cSel.has(c.ref) && cSel.size > 1 ? JSON.stringify([...cSel]) : undefined} class:sel={cSel.has(c.ref)} class:in={inBouquet.has(c.ref)}>
							<span class="grip"><GripVertical size={14} /></span>
							<button class="cb" onclick={() => toggleCat(c.ref)}>{#if cSel.has(c.ref)}<CheckSquare size={15} />{:else}<Square size={15} />{/if}</button>
							<Picon ref={c.ref} name={c.name} size={22} />
							<div class="grow">
								<div class="ellipsis small"><b>{c.name}</b></div>
								<div class="tiny dim ellipsis">{c.provider} · {c.orbital}{c.freq ? ` · ${c.freq} MHz` : ''}</div>
							</div>
							{#if c.quality === 'uhd'}<span class="chip uhd">UHD</span>{:else if c.quality === 'hd'}<span class="chip hd">HD</span>{/if}
							{#if c.crypted}<Lock size={12} color="var(--warn)" />{/if}
							{#if inBouquet.has(c.ref)}
								<span class="incheck" title={T('Bereits in diesem Bouquet')}><Check size={15} /></span>
							{:else}
								<button class="btn ghost icon sm add" onclick={() => addServices([c.ref])} disabled={!file} title={T('Hinzufügen')}><Plus size={16} /></button>
							{/if}
						</div>
					{/each}
					{#if cFiltered.length > cLimit}
						<button class="btn sm ghost more" onclick={() => (cLimit += 300)}>{T('Weitere')} {Math.min(300, cFiltered.length - cLimit)} {T('anzeigen')}</button>
					{/if}
				</div>
			</aside>
		</div>
	{/if}
</div>

<!-- ============ DIALOGS ============ -->
<Modal bind:open={() => !!pendingFile, (v) => { if (!v) pendingFile = null; }} title={T('Ungespeicherte Änderungen')} width={440}>
	<p class="muted" style="margin:0">„{name}{T('“ hat ungespeicherte Änderungen.')}</p>
	{#snippet footer()}
		<button class="btn" onclick={() => { const f = pendingFile!; pendingFile = null; open(f); }}>{T('Verwerfen')}</button>
		<button class="btn primary" onclick={async () => { const f = pendingFile!; pendingFile = null; await save(); open(f); }}>{T('Speichern & wechseln')}</button>
	{/snippet}
</Modal>

<Modal bind:open={newOpen} title="Neues {radio ? T('Radio') : 'TV'}-Bouquet" width={420}>
	<!-- svelte-ignore a11y_autofocus -->
	<input class="input" style="width:100%" placeholder={T('Name, z. B. Kinder')} bind:value={newName} autofocus onkeydown={(e) => e.key === 'Enter' && newName.trim() && createBouquet()} />
	{#snippet footer()}
		<button class="btn" onclick={() => (newOpen = false)}>{T('Abbrechen')}</button>
		<button class="btn primary" disabled={!newName.trim()} onclick={createBouquet}>{T('Anlegen')}</button>
	{/snippet}
</Modal>

<Modal bind:open={() => !!renameFile, (v) => { if (!v) renameFile = null; }} title={T('Bouquet umbenennen')} width={420}>
	<!-- svelte-ignore a11y_autofocus -->
	<input class="input" style="width:100%" bind:value={renameText} autofocus onkeydown={(e) => e.key === 'Enter' && doRename()} />
	{#snippet footer()}
		<button class="btn" onclick={() => (renameFile = null)}>{T('Abbrechen')}</button>
		<button class="btn primary" disabled={!renameText.trim()} onclick={doRename}>{T('Umbenennen')}</button>
	{/snippet}
</Modal>

<Modal bind:open={() => !!deleteFile, (v) => { if (!v) deleteFile = null; }} title={T('Bouquet löschen?')} width={440}>
	<p class="muted" style="margin:0">„{deleteFile?.name}{T('“ wird aus der Senderliste entfernt. Vorher wird automatisch ein Backup angelegt.')}</p>
	{#snippet footer()}
		<button class="btn" onclick={() => (deleteFile = null)}>{T('Abbrechen')}</button>
		<button class="btn danger" onclick={doDelete}><Trash2 size={15} /> {T('Löschen')}</button>
	{/snippet}
</Modal>

<Modal bind:open={() => !!target, (v) => { if (!v) target = null; }} title="{selected.size} Sender {target?.mode === 'move' ? 'verschieben' : 'kopieren'} nach …" width={440}>
	<div class="col" style="gap:4px">
		{#each side.filter((b) => b.file !== file) as b}
			<button class="pick" onclick={() => transfer(b)}><span class="grow ellipsis">{b.name}</span><span class="tiny dim">{b.count}</span></button>
		{/each}
	</div>
</Modal>

<Modal bind:open={backupsOpen} title={T('Backups der Senderliste')} width={640}>
	<p class="muted small" style="margin-top:0">{T('Vor Änderungen legt NextWebif automatisch Sicherungen an (höchstens alle 15 Minuten). Wiederherstellen überschreibt lamedb und alle Bouquets.')}</p>
	<div class="col" style="gap:6px">
		{#each backups as b}
			<div class="brow">
				<Archive size={16} />
				<div class="grow">
					<div class="small ellipsis mono">{b.name}</div>
					<div class="tiny dim">{fmtDateTime(b.created)} · {fmtBytes(b.size)}</div>
				</div>
				<a class="btn ghost icon sm" href={urls.backup(b.name)} title={T('Herunterladen')}><Download size={15} /></a>
				<button class="btn sm" onclick={() => restore(b)}><RotateCcw size={14} /> {T('Wiederherstellen')}</button>
				<button class="btn ghost icon sm" onclick={() => removeBackup(b)} title={T('Löschen')}><Trash2 size={15} /></button>
			</div>
		{:else}
			<div class="dim small">{T('Noch keine Backups.')}</div>
		{/each}
	</div>
	{#snippet footer()}
		<button class="btn primary" onclick={createBackup}><Archive size={15} /> {T('Jetzt sichern')}</button>
	{/snippet}
</Modal>

<style>
	.bq {
		max-width: none;
	}
	.cols {
		display: grid;
		grid-template-columns: 270px minmax(0, 1fr) 380px;
		gap: 16px;
		height: calc(100dvh - 175px - var(--nowbar));
		min-height: 520px;
	}
	.panel {
		min-height: 0;
		display: flex;
		flex-direction: column;
		overflow: hidden;
	}
	.pad {
		padding: 12px;
	}
	.full {
		width: 100%;
	}
	.seg.full {
		display: flex;
	}
	.seg.full button {
		flex: 1;
		justify-content: center;
	}
	.blist .bitems {
		flex: 1;
		overflow-y: auto;
		padding: 0 8px;
	}
	.bitem {
		display: flex;
		align-items: center;
		gap: 4px;
		padding: 4px 4px 4px 2px;
		border-radius: 11px;
		border: 1px solid transparent;
	}
	.bitem:hover {
		background: rgba(120, 120, 128, 0.13);
	}
	.bitem.active {
		background: var(--accent-soft);
		border-color: rgba(10, 132, 255, 0.35);
	}
	.bitem.hidden .bname {
		opacity: 0.5;
	}
	.bname {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		padding: 6px 4px;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		font-weight: 550;
		text-align: left;
		cursor: pointer;
	}
	.bname .ellipsis {
		max-width: 100%;
	}
	.bact,
	.eact {
		display: flex;
		opacity: 0;
		transition: opacity 0.15s;
	}
	.bitem:hover .bact,
	.bitem.active .bact,
	.entry:hover .eact {
		opacity: 1;
	}
	@media (hover: none) {
		.bact,
		.eact {
			opacity: 1;
		}
	}
	.grip {
		color: var(--text-3);
		cursor: grab;
		display: grid;
		place-items: center;
		padding: 4px 2px;
		touch-action: none;
	}
	.grip:hover {
		color: var(--text);
	}

	.ehead {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 12px 14px 8px;
	}
	.title-input {
		font: inherit;
		font-size: 1.25rem;
		font-weight: 680;
		letter-spacing: -0.02em;
		background: transparent;
		border: 1px solid transparent;
		border-radius: 10px;
		color: var(--text);
		padding: 4px 8px;
		min-width: 0;
		flex: 0 1 380px;
	}
	.title-input:hover {
		border-color: var(--line);
	}
	.title-input:focus {
		outline: none;
		border-color: rgba(10, 132, 255, 0.6);
		background: rgba(0, 0, 0, 0.5);
	}
	.save {
		min-width: 128px;
	}
	.etools {
		display: flex;
		gap: 8px;
		padding: 0 14px 10px;
		border-bottom: 1px solid var(--line);
		flex-wrap: wrap;
	}
	.input.sm {
		height: 32px;
		font-size: 0.86rem;
	}
	.pop {
		position: relative;
	}
	.menu {
		position: absolute;
		top: 38px;
		left: 0;
		z-index: 20;
		width: 220px;
		padding: 6px;
		background: rgba(28, 28, 30, 0.98);
		overflow: visible;
	}
	.menu button,
	.pick {
		display: flex;
		width: 100%;
		padding: 9px 10px;
		border: 0;
		border-radius: 9px;
		background: none;
		color: var(--text);
		font: inherit;
		font-size: 0.88rem;
		text-align: left;
		cursor: pointer;
	}
	.menu button:hover,
	.pick:hover {
		background: rgba(120, 120, 128, 0.208);
	}
	.selbar {
		display: flex;
		align-items: center;
		gap: 4px;
		padding: 8px 14px;
		background: var(--accent-soft);
		border-bottom: 1px solid var(--line);
		font-size: 0.88rem;
	}
	.selbar b {
		margin-right: 8px;
	}
	.entries {
		flex: 1;
		overflow-y: auto;
		padding: 6px 8px 20px;
	}
	.entry {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 5px 8px 5px 2px;
		border-radius: 10px;
		border: 1px solid transparent;
	}
	.entry:hover {
		background: rgba(120, 120, 128, 0.13);
	}
	.entry.sel {
		background: rgba(10, 132, 255, 0.14);
		border-color: rgba(10, 132, 255, 0.3);
	}
	.entry.missing {
		background: rgba(255, 159, 10, 0.05);
	}
	.entry.marker {
		margin-top: 10px;
		padding-top: 7px;
		padding-bottom: 7px;
		background: var(--fill-4);
		color: var(--accent-text);
	}
	.entry.marker.sel {
		background: rgba(10, 132, 255, 0.22);
	}
	.mname {
		border: 0;
		background: none;
		color: inherit;
		font: inherit;
		font-weight: 700;
		font-size: 0.78rem;
		text-transform: uppercase;
		letter-spacing: 0.07em;
		text-align: left;
		cursor: text;
		padding: 0;
	}
	.ename {
		display: block;
		width: 100%;
		border: 0;
		background: none;
		color: var(--text);
		font: inherit;
		font-weight: 560;
		font-size: 0.9rem;
		text-align: left;
		padding: 0;
		cursor: default;
	}
	.custom {
		color: var(--accent);
		font-size: 0.75rem;
	}
	.cb {
		border: 0;
		background: none;
		color: var(--text-3);
		display: grid;
		place-items: center;
		padding: 2px;
		cursor: pointer;
	}
	.sel .cb {
		color: var(--accent);
	}
	.pos {
		width: 24px;
		text-align: right;
		flex: none;
	}
	.chips {
		display: flex;
		gap: 4px;
	}
	.efoot {
		padding: 8px 14px;
		border-top: 1px solid var(--line);
		display: flex;
		align-items: center;
		gap: 4px;
		flex-wrap: wrap;
	}

	.catalog .clist {
		flex: 1;
		overflow-y: auto;
		padding: 0 8px 12px;
	}
	.crow {
		display: flex;
		align-items: center;
		gap: 7px;
		padding: 5px 4px 5px 0;
		border-radius: 10px;
	}
	.crow:hover {
		background: rgba(120, 120, 128, 0.13);
	}
	.crow.sel {
		background: rgba(10, 132, 255, 0.14);
	}
	.crow.in {
		opacity: 0.55;
	}
	.incheck {
		color: var(--ok);
		width: 30px;
		display: grid;
		place-items: center;
	}
	.add {
		color: var(--accent);
	}
	.more {
		width: 100%;
		margin-top: 6px;
	}
	.filters .btn {
		flex: 1;
	}
	.selbar.cat {
		padding: 8px 12px;
	}
	.brow {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 10px;
		border-radius: 12px;
		border: 1px solid var(--line);
		background: rgba(120, 120, 128, 0.078);
	}
	:global(.sortable-ghost) {
		opacity: 0.35;
		background: var(--accent-soft) !important;
	}
	:global(.sortable-drag) {
		background: var(--panel-solid) !important;
		border-radius: 10px;
		box-shadow: 0 16px 40px -10px rgba(0, 0, 0, 0.8);
	}
	.mtabs {
		display: flex;
		margin-bottom: 12px;
	}
	.mtabs button {
		flex: 1;
		justify-content: center;
	}

	@media (max-width: 1400px) {
		.cols {
			grid-template-columns: 240px minmax(0, 1fr) 330px;
		}
	}
	@media (max-width: 1100px) {
		.cols {
			grid-template-columns: 220px minmax(0, 1fr);
		}
		.catalog {
			grid-column: 1 / -1;
			height: 520px;
		}
		.cols {
			height: auto;
		}
		.editor {
			height: calc(100dvh - 200px);
		}
	}
	@media (max-width: 860px) {
		.cols {
			grid-template-columns: 1fr;
			height: calc(100dvh - 250px - var(--nowbar));
		}
		.cols > * {
			display: none !important;
			height: 100%;
		}
		.cols[data-tab='list'] .blist,
		.cols[data-tab='edit'] .editor,
		.cols[data-tab='catalog'] .catalog {
			display: flex !important;
		}
		.ehead {
			flex-wrap: wrap;
		}
		.title-input {
			flex: 1 1 100%;
		}
	}
</style>
