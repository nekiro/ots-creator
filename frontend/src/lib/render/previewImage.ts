import type { FrameGroup } from "../api";
import { compose, stackBottomRight, type PixelSource } from "./compose";
import type { TexturePos } from "./layout";
import { addonRows, type OutfitColors } from "./outfit";

export interface PreviewImageInput {
	frameGroup: FrameGroup;
	mountGroup: FrameGroup | null;
	size: number;
	pos: TexturePos;
	isOutfit: boolean;
	mount: boolean;
	/** Addon mask: addon n is bit 1 << (n - 1), drawn from pattern row n. */
	addons: number;
	colors: OutfitColors | null;
	get: PixelSource;
}

/** Outfits with a second pattern Z show it while mounted. */
export function mountedPattern(frameGroup: FrameGroup, isOutfit: boolean, mount: boolean): boolean {
	return isOutfit && mount && frameGroup.patternZ > 1;
}

export function renderPreviewImage(input: PreviewImageInput): { image: ImageData; riderOffset: [number, number] } {
	const { frameGroup, mountGroup, size, pos, isOutfit, colors, get } = input;
	const addons = isOutfit ? addonRows(frameGroup.patternY, input.addons) : [];
	const mounted = mountedPattern(frameGroup, isOutfit, input.mount);
	const riderPos = { ...pos, z: mounted ? 1 : pos.z };
	const rider = compose(frameGroup, frameGroup.sprites, size, { pos: riderPos, addons, colors }, get);
	if (!mounted || !mountGroup) return { image: rider, riderOffset: [0, 0] };
	const mountPos = {
		layer: 0,
		x: Math.min(pos.x, mountGroup.patternX - 1),
		y: 0,
		z: 0,
		frame: pos.frame % mountGroup.frames,
	};
	const stacked = stackBottomRight([
		compose(mountGroup, mountGroup.sprites, size, { pos: mountPos, colors }, get),
		rider,
	]);
	return { image: stacked.image, riderOffset: stacked.offsets[1] };
}
