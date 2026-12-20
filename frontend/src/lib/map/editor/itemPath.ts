/** Place of an item in a tile: -1 is the ground, n the items index; path walks into container contents. */
export interface ItemPath {
	index: number;
	path: number[];
}

export const pathKey = (at: ItemPath) => [at.index, ...at.path].join("/");

/** Where an item is after another one was removed; null when it went away with it. */
export function afterRemoval(at: ItemPath, removed: ItemPath): ItemPath | null {
	const steps = [at.index, ...at.path];
	const removedSteps = [removed.index, ...removed.path];
	const depth = removedSteps.length - 1;
	if (steps.length <= depth || removedSteps.some((step, level) => level < depth && step !== steps[level])) return at;
	if (steps[depth] === removedSteps[depth]) return null;
	// The ground (-1) is not in the items list: nothing moves when it goes away.
	if (removedSteps[depth] >= 0 && steps[depth] > removedSteps[depth]) steps[depth]--;
	return { index: steps[0], path: steps.slice(1) };
}

/** Where an item is after a tile item moved from one index to another. */
export function afterMove(at: ItemPath, from: number, to: number): ItemPath {
	let index = at.index;
	if (index === from) index = to;
	else if (from < index && index <= to) index--;
	else if (to <= index && index < from) index++;
	return { index, path: at.path };
}
