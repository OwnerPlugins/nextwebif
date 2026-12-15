import { player } from './state.svelte';

/**
 * Marks an element as the place where the global player should sit. The
 * player (rendered once in the layout) is positioned over it, so it keeps
 * playing when the user navigates away and the slot disappears.
 */
export function dock(node: HTMLElement) {
	let raf = 0;
	const update = () => {
		cancelAnimationFrame(raf);
		raf = requestAnimationFrame(() => {
			const r = node.getBoundingClientRect();
			player.dock = { x: r.left, y: r.top, w: r.width, h: r.height };
		});
	};
	const ro = new ResizeObserver(update);
	ro.observe(node);
	window.addEventListener('resize', update);
	window.addEventListener('scroll', update, true);
	update();
	return {
		destroy() {
			cancelAnimationFrame(raf);
			ro.disconnect();
			window.removeEventListener('resize', update);
			window.removeEventListener('scroll', update, true);
			player.dock = null;
		}
	};
}
