import type { EpgEvent } from './types';
import { T as tr, locale } from './i18n/index.svelte';

// formatters follow the UI language
const fmts = new Map<string, Intl.DateTimeFormat>();
function fmt(kind: 'time' | 'day' | 'long') {
	const key = locale() + kind;
	let f = fmts.get(key);
	if (!f) {
		const o: Intl.DateTimeFormatOptions =
			kind === 'time'
				? { hour: '2-digit', minute: '2-digit' }
				: kind === 'day'
					? { weekday: 'short', day: '2-digit', month: '2-digit' }
					: { weekday: 'long', day: 'numeric', month: 'long' };
		f = new Intl.DateTimeFormat(locale(), o);
		fmts.set(key, f);
	}
	return f;
}

export const fmtTime = (ts: number) => (ts ? fmt('time').format(new Date(ts * 1000)) : '–');
export const fmtDay = (ts: number) => fmt('day').format(new Date(ts * 1000));
export const fmtDayLong = (ts: number) => fmt('long').format(new Date(ts * 1000));
export const fmtDateTime = (d: Date | string | number) =>
	new Date(d).toLocaleString(locale(), { dateStyle: 'short', timeStyle: 'short' });

export function fmtRelDay(ts: number) {
	const d = new Date(ts * 1000);
	const today = new Date();
	const diff = Math.round((new Date(d.toDateString()).getTime() - new Date(today.toDateString()).getTime()) / 86400000);
	if (diff === 0) return tr('Heute');
	if (diff === 1) return tr('Morgen');
	if (diff === -1) return tr('Gestern');
	return fmtDay(ts);
}

export function progress(e: Pick<EpgEvent, 'begin' | 'duration'> | undefined | null, now: number) {
	if (!e || !e.duration) return 0;
	return Math.max(0, Math.min(1, (now - e.begin) / e.duration));
}

export function fmtMinutes(sec: number) {
	const m = Math.round(sec / 60);
	if (m < 60) return tr('{m} Min.', { m });
	const h = Math.floor(m / 60);
	return m % 60 ? tr('{h} Std. {m} Min.', { h, m: m % 60 }) : tr('{h} Std.', { h });
}

export function remaining(e: EpgEvent, now: number) {
	const r = e.begin + e.duration - now;
	return r > 0 ? tr('noch {time}', { time: fmtMinutes(r) }) : '';
}

export function fmtBytes(n: number) {
	if (!n) return '–';
	const u = ['B', 'KB', 'MB', 'GB', 'TB'];
	let i = 0;
	while (n >= 1000 && i < u.length - 1) {
		n /= 1000;
		i++;
	}
	return `${n.toFixed(n < 10 && i > 0 ? 1 : 0)} ${u[i]}`;
}

export const isMarker = (ref: string) => /^1:(64|320|832):/.test(ref);

export function initials(name: string) {
	const clean = name.replace(/\b(HD|UHD|SD|4K)\b/g, '').trim();
	const parts = clean.split(/[\s\-.]+/).filter(Boolean);
	if (parts.length === 0) return '?';
	if (parts.length === 1) return parts[0].slice(0, 3);
	return (parts[0][0] + parts[1][0] + (parts[2]?.[0] ?? '')).toUpperCase();
}

export function hue(s: string) {
	let h = 0;
	for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) >>> 0;
	return h % 360;
}

export function debounce<T extends (...a: any[]) => void>(fn: T, ms = 250) {
	let t: ReturnType<typeof setTimeout>;
	return (...a: Parameters<T>) => {
		clearTimeout(t);
		t = setTimeout(() => fn(...a), ms);
	};
}

export const uid = () => Math.random().toString(36).slice(2, 10);
