// Linux input key codes as used by enigma2 / OpenWebif remotecontrol
export const KEY = {
	POWER: 116, MUTE: 113, VOLUP: 115, VOLDOWN: 114,
	K1: 2, K2: 3, K3: 4, K4: 5, K5: 6, K6: 7, K7: 8, K8: 9, K9: 10, K0: 11,
	UP: 103, DOWN: 108, LEFT: 105, RIGHT: 106, OK: 352, EXIT: 174, BACK: 158,
	MENU: 139, INFO: 358, EPG: 365, HELP: 138,
	RED: 398, GREEN: 399, YELLOW: 400, BLUE: 401,
	CHUP: 402, CHDOWN: 403, PREV: 412, NEXT: 407,
	TV: 377, RADIO: 385, TEXT: 388, AUDIO: 392, SUBTITLE: 370, VIDEO: 393,
	PLAY: 207, PAUSE: 119, PLAYPAUSE: 164, STOP: 128, RECORD: 167, REWIND: 168, FASTFORWARD: 208
} as const;

// keyboard → remote, used on the remote page
export const keyboardMap: Record<string, number> = {
	ArrowUp: KEY.UP, ArrowDown: KEY.DOWN, ArrowLeft: KEY.LEFT, ArrowRight: KEY.RIGHT,
	Enter: KEY.OK, Escape: KEY.EXIT, Backspace: KEY.EXIT,
	'1': KEY.K1, '2': KEY.K2, '3': KEY.K3, '4': KEY.K4, '5': KEY.K5, '6': KEY.K6, '7': KEY.K7, '8': KEY.K8, '9': KEY.K9, '0': KEY.K0,
	m: KEY.MENU, i: KEY.INFO, e: KEY.EPG, t: KEY.TEXT, a: KEY.AUDIO,
	r: KEY.RED, g: KEY.GREEN, y: KEY.YELLOW, b: KEY.BLUE,
	PageUp: KEY.CHUP, PageDown: KEY.CHDOWN, '+': KEY.VOLUP, '-': KEY.VOLDOWN, ' ': KEY.PLAYPAUSE
};
