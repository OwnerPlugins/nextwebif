import { T } from './i18n/index.svelte';
import type { AppInfo, Service, Signal, Status, WebUI } from './types';

export const auth = $state({ needed: false, setup: false });

export const live = $state<{
	app: AppInfo | null;
	status: Status | null;
	signal: Signal | null;
	online: boolean;
	error: string;
	webuis: WebUI[];
}>({ app: null, status: null, signal: null, online: true, error: '', webuis: [] });

/** Link to another web interface on the receiver, as the browser reaches it. */
export function webuiUrl(u: WebUI) {
	const host = location.hostname.includes(':') ? `[${location.hostname}]` : location.hostname;
	const def = u.scheme === 'https' ? 443 : 80;
	return `${u.scheme}://${host}${u.port === def ? '' : ':' + u.port}${u.path || '/'}`;
}

// ---- the browser player ----
// One player lives in the layout and survives navigation. Pages can "dock" it
// into a slot (Live-TV); everywhere else it shrinks to a mini player.
export interface DockRect {
	x: number;
	y: number;
	w: number;
	h: number;
}
export const player = $state<{
	ref: string;
	name: string;
	open: boolean;
	live: boolean;
	list: Service[];
	dock: DockRect | null;
	muted: boolean;
	volume: number;
	paused: boolean;
}>({ ref: '', name: '', open: false, live: true, list: [], dock: null, muted: false, volume: 1, paused: false });

/** Start playing a service (or recording) in the browser. */
export function play(ref: string, name: string, opts: { list?: Service[]; live?: boolean } = {}) {
	if (opts.list) player.list = opts.list.filter((s) => !s.marker);
	player.live = opts.live ?? !ref.includes(':/');
	player.ref = ref;
	player.name = name;
	player.paused = false;
	player.open = true;
}

/** Next/previous channel of the list the stream was started from. */
export function zapStep(dir: 1 | -1) {
	const l = player.list;
	if (!l.length) return;
	const i = l.findIndex((s) => s.ref === player.ref);
	const n = l[(i + dir + l.length) % l.length];
	play(n.ref, n.name);
}

export function closePlayer() {
	player.open = false;
	player.ref = '';
}

let es: EventSource | null = null;

export function connectEvents() {
	es?.close();
	es = new EventSource('/api/events');
	es.addEventListener('status', (e) => {
		live.status = JSON.parse((e as MessageEvent).data);
		live.online = true;
		live.error = '';
	});
	es.addEventListener('signal', (e) => (live.signal = JSON.parse((e as MessageEvent).data)));
	es.addEventListener('offline', (e) => {
		live.online = false;
		live.error = JSON.parse((e as MessageEvent).data).error;
	});
	es.onerror = () => {
		live.online = false;
		live.error = T('Verbindung zu NextWebif unterbrochen');
	};
	es.onopen = () => (live.online = true);
}

// ---- toasts ----
export interface Toast {
	id: number;
	text: string;
	kind: 'info' | 'ok' | 'error';
}
export const toasts = $state<Toast[]>([]);
let tid = 0;
export function toast(text: string, kind: Toast['kind'] = 'info', ms = 3500) {
	const id = ++tid;
	toasts.push({ id, text, kind });
	setTimeout(() => {
		const i = toasts.findIndex((t) => t.id === id);
		if (i >= 0) toasts.splice(i, 1);
	}, ms);
}
export function toastError(e: unknown) {
	toast(e instanceof Error ? e.message : String(e), 'error', 6000);
}

// a ticking clock for progress bars
export const clock = $state({ now: Math.floor(Date.now() / 1000) });
setInterval(() => (clock.now = Math.floor(Date.now() / 1000)), 15000);
