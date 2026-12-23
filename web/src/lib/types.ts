export interface AppInfo {
	name: string;
	language?: string;
	version: string;
	adapter: string;
	mock: boolean;
	bouquetEditor: boolean;
	streamMode: string;
	ffmpeg: boolean;
	authRequired: boolean;
	transcoding: boolean;
}

export interface EpgEvent {
	id: number;
	serviceRef: string;
	serviceName: string;
	title: string;
	short: string;
	long: string;
	begin: number;
	duration: number;
}

export interface Status {
	serviceRef: string;
	serviceName: string;
	event?: EpgEvent;
	volume: number;
	muted: boolean;
	standby: boolean;
	recording: boolean;
}

export interface Signal {
	snr: number;
	db: string;
	agc: number;
	ber: number;
}

export interface Tuner {
	name: string;
	type: string;
	live?: string;
	rec?: string;
	stream?: string;
}

export interface DeviceInfo {
	brand: string;
	model: string;
	chipset: string;
	image: string;
	enigma: string;
	kernel: string;
	webif: string;
	uptime: string;
	tuners: Tuner[] | null;
	disks: { model: string; mount: string; capacity: string; free: string }[] | null;
	ifaces: { name: string; ip: string; mac: string }[] | null;
}

export interface Bouquet {
	ref: string;
	name: string;
}

export interface Service {
	ref: string;
	name: string;
	number?: number;
	marker?: boolean;
}

export interface Timer {
	serviceRef: string;
	serviceName: string;
	name: string;
	description: string;
	begin: number;
	end: number;
	state: number;
	disabled: boolean;
	repeated: number;
	eventId: number;
	justplay: boolean;
}

export interface Movie {
	ref: string;
	filename: string;
	title: string;
	description: string;
	service: string;
	begin: number;
	length: string;
	size: number;
}

export interface MovieList {
	directory: string;
	folders: string[] | null;
	movies: Movie[];
}

export interface Setting {
	key: string;
	value: string;
}

export interface BqSummary {
	file: string;
	name: string;
	count: number;
	hidden?: boolean;
	radio: boolean;
}

export type EntryType = 'service' | 'marker' | 'spacer' | 'subbouquet' | 'alternative' | 'stream' | 'other';

export interface BqEntry {
	type: EntryType;
	ref: string;
	name: string;
	custom?: boolean;
	extra?: string[];
	provider?: string;
	orbital?: string;
	quality?: string;
	crypted?: boolean;
	missing?: boolean;
	// client only
	uid?: string;
}

export interface BqFile {
	file: string;
	name: string;
	radio: boolean;
	entries: BqEntry[];
}

export interface CatalogService {
	ref: string;
	name: string;
	provider: string;
	kind: 'tv' | 'radio' | 'data';
	quality: '' | 'sd' | 'hd' | 'uhd';
	orbital: string;
	sid: number;
	crypted: boolean;
	freq?: number;
	bouquets?: string[];
}

export interface BackupInfo {
	name: string;
	size: number;
	created: string;
}

export interface StreamConfig {
	mode: 'direct' | 'ffmpeg' | 'transcode' | 'external';
	port: number;
	transcodePort: number;
	ffmpegPath: string;
	audioBitrate: string;
	externalUrl: string;
	publicHost: string;
}

export interface AppConfig {
	backend: 'auto' | 'bridge' | 'openwebif';
	openwebifUrl: string;
	openwebifUser: string;
	openwebifPassword: string;
	settingsDir: string;
	backupDir: string;
	piconDirs: string[];
	autoReload: boolean;
	password: string;
	passwordSet: boolean;
	stream: StreamConfig;
}

export interface PkgJob {
	id: string;
	file: string;
	started: string;
	state: 'running' | 'ok' | 'failed' | 'unknown';
	exitCode?: number;
	output?: string;
}

export interface WebifStatus {
	enabled: boolean;
	port: number;
	listening: boolean;
	error: string;
	openwebifInstalled: boolean;
	openwebifPort: number;
	unknown: { endpoint: string; last: number }[];
}

export interface WebUI {
	id: string;
	name: string;
	port: number;
	scheme: string;
	path?: string;
	process: string;
}
