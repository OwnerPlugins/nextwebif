import { T as tr } from './i18n/index.svelte';
import type {
	AppConfig, AppInfo, BackupInfo, Bouquet, BqEntry, BqFile, BqSummary, CatalogService, DeviceInfo,
	EpgEvent, MovieList, PkgJob, Service, WebifStatus, WebUI, Setting, Signal, Status, Timer, Tuner
} from './types';
import { auth } from './state.svelte';

export class ApiError extends Error {
	constructor(public status: number, message: string) {
		super(message);
	}
}

async function req<T>(method: string, path: string, body?: unknown): Promise<T> {
	const init: RequestInit = { method, headers: { 'X-NextWebif': '1' } };
	if (body instanceof Blob || body instanceof File) {
		init.body = body;
	} else if (body !== undefined) {
		init.body = JSON.stringify(body);
		(init.headers as Record<string, string>)['Content-Type'] = 'application/json';
	}
	let res: Response;
	try {
		res = await fetch('/api' + path, init);
	} catch {
		throw new ApiError(0, tr('NextWebif ist nicht erreichbar'));
	}
	const text = await res.text();
	if (res.status === 401 && path !== '/login') auth.needed = true;
	if (res.status === 403 && text.includes('"setup":true')) auth.setup = true;
	let data: any = undefined;
	try {
		data = text ? JSON.parse(text) : undefined;
	} catch {
		/* not json */
	}
	if (!res.ok) throw new ApiError(res.status, data?.error ?? (text || res.statusText));
	return data as T;
}

const q = (o: Record<string, string | number | boolean | undefined>) => {
	const p = new URLSearchParams();
	for (const [k, v] of Object.entries(o)) if (v !== undefined && v !== '') p.set(k, String(v));
	const s = p.toString();
	return s ? '?' + s : '';
};

const enc = encodeURIComponent;

export const api = {
	app: () => req<AppInfo>('GET', '/app'),
	session: () => req<{ authRequired: boolean; authenticated: boolean; setupRequired: boolean }>('GET', '/session'),
	setup: (password: string, open = false) => req('POST', '/setup', { password, open }),
	login: (password: string) => req('POST', '/login', { password }),
	logout: () => req('POST', '/logout'),

	status: () => req<Status>('GET', '/status'),
	info: () => req<DeviceInfo>('GET', '/info'),
	signal: () => req<Signal>('GET', '/signal'),
	tuners: () => req<Tuner[]>('GET', '/tuners'),
	bouquets: (radio = false) => req<Bouquet[]>('GET', '/bouquets' + q({ radio: radio ? 1 : undefined })),
	services: (ref: string) => req<Service[]>('GET', '/services' + q({ ref })),
	zap: (ref: string) => req('POST', '/zap', { ref }),
	key: (code: number, long = false) => req('POST', '/key', { code, long }),
	volume: (action: string) => req('POST', '/volume', { action }),
	power: (state: number) => req('POST', '/power', { state }),
	setLanguage: (language: string) => req('PUT', '/language', { language }),
	webuis: () => req<WebUI[]>('GET', '/webuis'),
	webif: {
		get: () => req<WebifStatus>('GET', '/webif'),
		set: (enabled: boolean) => req<{ ok: boolean; message: string }>('PUT', '/webif', { enabled })
	},
	packages: {
		jobs: () => req<PkgJob[]>('GET', '/packages/jobs'),
		job: (id: string) => req<PkgJob>('GET', '/packages/jobs/' + id)
	},
	message: (text: string, type = 1, timeout = 10) => req('POST', '/message', { text, type, timeout }),

	epgNow: (bref: string) => req<EpgEvent[]>('GET', '/epg/now' + q({ bref })),
	epgNext: (bref: string) => req<EpgEvent[]>('GET', '/epg/next' + q({ bref })),
	epgService: (ref: string) => req<EpgEvent[]>('GET', '/epg/service' + q({ ref })),
	epgMulti: (bref: string, from: number, to: number) => req<EpgEvent[]>('GET', '/epg/multi' + q({ bref, from, to })),
	epgSearch: (query: string) => req<EpgEvent[]>('GET', '/epg/search' + q({ q: query })),

	timers: () => req<Timer[]>('GET', '/timers'),
	timerAdd: (t: Partial<Timer> & { serviceRef: string; eventId?: number }) => req('POST', '/timers', t),
	timerDelete: (t: Timer) => req('DELETE', '/timers' + q({ ref: t.serviceRef, begin: t.begin, end: t.end })),
	timerToggle: (t: Timer) => req('POST', '/timers/toggle', { ref: t.serviceRef, begin: t.begin, end: t.end }),

	movies: (dir = '') => req<MovieList>('GET', '/movies' + q({ dir })),
	movieDelete: (ref: string) => req('DELETE', '/movies' + q({ ref })),

	settings: () => req<Setting[]>('GET', '/settings'),
	setSetting: (key: string, value: string) => req('PUT', '/settings', { key, value }),
	config: () => req<AppConfig>('GET', '/config'),
	saveConfig: (c: AppConfig) => req('PUT', '/config', c),

	bq: {
		list: () => req<{ tv: BqSummary[]; radio: BqSummary[] }>('GET', '/bq'),
		catalog: () => req<CatalogService[]>('GET', '/bq/catalog'),
		get: (file: string) => req<BqFile>('GET', '/bq/file/' + enc(file)),
		save: (file: string, name: string, entries: BqEntry[]) =>
			req('PUT', '/bq/file/' + enc(file), {
				name,
				entries: entries.map(({ type, ref, name, custom, extra }) => ({ type, ref, name, custom, extra }))
			}),
		create: (name: string, radio: boolean) => req<{ file: string }>('POST', '/bq', { name, radio }),
		remove: (file: string) => req('DELETE', '/bq/file/' + enc(file)),
		order: (radio: boolean, files: string[]) => req('PUT', '/bq/order', { radio, files }),
		hidden: (file: string, hidden: boolean) => req('PUT', '/bq/hidden', { file, hidden }),
		reload: () => req('POST', '/bq/reload'),
		backups: () => req<BackupInfo[]>('GET', '/bq/backups'),
		backup: (label = '') => req<{ name: string }>('POST', '/bq/backups', { label }),
		restore: (name: string) => req<{ files: number }>('POST', '/bq/backups/' + enc(name) + '/restore'),
		deleteBackup: (name: string) => req('DELETE', '/bq/backups/' + enc(name)),
		importFile: (f: File) => req<{ files: number }>('POST', '/bq/import', f)
	}
};

export const urls = {
	stream: (ref: string, mode = 'auto', audio = 0) => '/api/stream' + q({ ref, mode, audio: audio || undefined }),
	hls: (sid: string, ref: string, mode = 'auto', audio = 0) =>
		`/api/hls/${sid}/index.m3u8` + q({ ref, mode, audio: audio || undefined }),
	picon: (ref: string, name = '') => '/api/picon' + q({ ref, name }),
	screenshot: (mode = 'all', w = 1280) => '/api/screenshot' + q({ mode, w, t: Date.now() }),
	m3u: (ref: string, name: string) => '/api/m3u' + q({ ref, name }),
	file: (path: string, download = false) => '/api/file' + q({ path, download: download ? 1 : undefined }),
	backup: (name: string) => '/api/bq/backups/' + enc(name),
	export: () => '/api/bq/export'
};
