import Sortable from 'sortablejs';

export interface SortableOpts {
	handle?: string;
	group?: Sortable.Options['group'];
	sort?: boolean;
	disabled?: boolean;
	/** reorder inside the list – the DOM is reverted, update your array */
	onMove?: (from: number, to: number) => void;
	/** element dropped in from another list (e.g. the catalog) */
	onAdd?: (el: HTMLElement, index: number) => void;
}

/**
 * Svelte action around SortableJS. SortableJS moves DOM nodes itself, which
 * would confuse Svelte's keyed each blocks, so every change is reverted in the
 * DOM and reported through callbacks instead – Svelte then re-renders.
 */
export function sortable(node: HTMLElement, opts: SortableOpts) {
	let current = opts;
	const s = Sortable.create(node, {
		animation: 160,
		handle: opts.handle,
		group: opts.group,
		sort: opts.sort ?? true,
		disabled: opts.disabled,
		draggable: '[data-sortable]',
		ghostClass: 'sortable-ghost',
		chosenClass: 'sortable-chosen',
		dragClass: 'sortable-drag',
		fallbackOnBody: true,
		delayOnTouchOnly: true,
		delay: 180,
		onEnd(evt) {
			if (evt.from !== evt.to) return;
			const { oldDraggableIndex: o, newDraggableIndex: n, item, from } = evt;
			if (o === undefined || n === undefined || o === n) return;
			// revert DOM move
			const items = Array.from(from.querySelectorAll(':scope > [data-sortable]')).filter((x) => x !== item);
			from.insertBefore(item, items[o] ?? null);
			current.onMove?.(o, n);
		},
		onAdd(evt) {
			const { item, newDraggableIndex } = evt;
			const clone = (evt as any).clone as HTMLElement | undefined;
			const data = { ...(item as HTMLElement).dataset };
			// put the original element back where it came from (Svelte owns it)
			if ((evt as any).pullMode === 'clone' && clone && clone.parentNode) clone.replaceWith(item);
			else item.remove();
			const fake = document.createElement('div');
			Object.assign(fake.dataset, data);
			current.onAdd?.(fake, newDraggableIndex ?? 0);
		}
	});
	return {
		update(o: SortableOpts) {
			current = o;
			s.option('disabled', !!o.disabled);
		},
		destroy() {
			s.destroy();
		}
	};
}
