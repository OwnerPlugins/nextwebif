// Tiny i18n: the German UI text is the key, translations live in one JSON
// file per language (loaded on demand). Missing entries fall back to English,
// then to the German original.

export const LANGS = [
	{ code: 'de', name: 'Deutsch' },
	{ code: 'en', name: 'English' },
	{ code: 'tr', name: 'Türkçe' },
	{ code: 'nl', name: 'Nederlands' },
	{ code: 'fr', name: 'Français' },
	{ code: 'it', name: 'Italiano' },
	{ code: 'es', name: 'Español' },
	{ code: 'pl', name: 'Polski' }
] as const;

export type Lang = (typeof LANGS)[number]['code'];

const loaders: Record<string, () => Promise<{ default: Record<string, string> }>> = {
	en: () => import('./en.json'),
	tr: () => import('./tr.json'),
	nl: () => import('./nl.json'),
	fr: () => import('./fr.json'),
	it: () => import('./it.json'),
	es: () => import('./es.json'),
	pl: () => import('./pl.json')
};

const LOCALES: Record<string, string> = { de: 'de-DE', en: 'en-GB', tr: 'tr-TR', nl: 'nl-NL', fr: 'fr-FR', it: 'it-IT', es: 'es-ES', pl: 'pl-PL' };

export const i18n = $state<{ lang: Lang; setting: string; dict: Record<string, string>; fallback: Record<string, string> }>({
	lang: 'de',
	setting: 'auto',
	dict: {},
	fallback: {}
});

/** BCP-47 locale for dates and numbers. */
export function locale() {
	return LOCALES[i18n.lang] ?? 'de-DE';
}

function browserLang(): Lang {
	for (const l of navigator.languages ?? [navigator.language]) {
		const c = l.slice(0, 2).toLowerCase();
		if (LANGS.some((x) => x.code === c)) return c as Lang;
	}
	return 'en';
}

/** setting: 'auto' or a language code. */
export async function setLanguage(setting: string) {
	const lang: Lang = setting && setting !== 'auto' && LANGS.some((x) => x.code === setting) ? (setting as Lang) : browserLang();
	i18n.setting = setting || 'auto';
	if (lang === 'de') {
		i18n.dict = {};
		i18n.fallback = {};
	} else {
		const [d, f] = await Promise.all([loaders[lang]?.(), lang === 'en' ? undefined : loaders.en()]);
		i18n.dict = d?.default ?? {};
		i18n.fallback = f?.default ?? {};
	}
	i18n.lang = lang;
	document.documentElement.lang = lang;
}

/**
 * Translate a German UI string. Placeholders like {name} are filled from vars.
 */
export function T(s: string, vars?: Record<string, string | number | undefined | null>): string {
	let out = s;
	if (i18n.lang !== 'de') out = i18n.dict[s] || i18n.fallback[s] || s;
	if (vars) out = out.replace(/\{(\w+)\}/g, (m, k) => (vars[k] ?? '') + '');
	return out;
}
