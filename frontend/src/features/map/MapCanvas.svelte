<script lang="ts">
	import { onMount } from "svelte";
	import { errorMessage } from "../../lib/api";
	import { openContextMenu, type MenuEntry } from "../../lib/menu.svelte";
	import { spriteCache } from "../../lib/render/sprites";
	import { app, toast } from "../../lib/state/app.svelte";
	import {
		MapService,
		samePos,
		type Clip,
		type DoodadBuffer,
		type DrawRequest,
		type PlacedItem,
		type Position,
	} from "../../lib/map/data/api";
	import { Appearances } from "../../lib/map/data/appearances";
	import { ChunkStore, TileFlags } from "../../lib/map/data/chunks";
	import { GeoStore } from "../../lib/map/render/geo";
	import { rendered } from "../../lib/map/render/rendered";
	import { mapCommands, spriteSize } from "../../lib/map/view/commands";
	import {
		AREA_BRUSH_KINDS,
		DRAG_THRESHOLD,
		FPS_POLL_MS,
		GHOST_ALPHA,
		MAX_BRUSH_SIZE,
		PREVIEW_COLORS,
		REDRAW_DELAY,
		SMEAR_BRUSH_KINDS,
		WHEEL_PAN_TILES,
	} from "../../lib/map/constants";
	import { computePreview, tileKey, type MapDrag } from "../../lib/map/editor/ghostPreview";
	import { describeTile } from "../../lib/map/editor/hoverText";
	import { drawLabels, loadLabelFonts } from "../../lib/map/render/labels";
	import { markersOf } from "../../lib/map/render/markers";
	import { MapRenderer } from "../../lib/map/render/renderer";
	import { bresenhamLine, screenToTile } from "../../lib/map/editor/tileGeometry";
	import { clamp } from "../../lib/util/math";
	import { isTyping } from "../../lib/ui/typing";
	import { edit, map, onMapChange, setCam, useCreature, type BrushSel } from "../../lib/map/state.svelte";
	import {
		mapContextMenu,
		openText,
		readableIndex,
		tilePicks,
		usePick,
		type TilePicks,
	} from "../../lib/map/view/menus";
	import { TOP_ORDER } from "../../lib/map/data/items";
	import { collab, sendPresence } from "../../lib/map/collab.svelte";
	import { drawPeers } from "../../lib/map/render/peers";
	import { toCss } from "../../lib/pixelscale";
	import FloorLadder from "./FloorLadder.svelte";
	import SelectionBar from "./SelectionBar.svelte";
	import SuggestPopup from "./SuggestPopup.svelte";
	import ZoomControl from "./ZoomControl.svelte";

	let { hoverText = $bindable("") }: { hoverText?: string } = $props();

	let canvas = $state<HTMLCanvasElement>();
	let overlay = $state<HTMLCanvasElement>();
	let host = $state<HTMLDivElement>();
	let renderer: MapRenderer | null = null;
	let glError = $state("");
	let width = 0;
	let height = 0;

	const stores = new Map<number, ChunkStore>();
	const geos = new Map<number, GeoStore>();
	const looks = new Appearances(() => requestDraw());

	function store(id: number): ChunkStore {
		let chunkStore = stores.get(id);
		if (!chunkStore) {
			chunkStore = new ChunkStore(id, () => requestDraw());
			stores.set(id, chunkStore);
		}
		return chunkStore;
	}

	function geoOf(id: number): GeoStore {
		let geoStore = geos.get(id);
		if (!geoStore) {
			geoStore = new GeoStore(id, () => requestDraw());
			geos.set(id, geoStore);
		}
		return geoStore;
	}

	let raf = 0;
	let animTimer = 0;
	function requestDraw() {
		if (raf) return;
		raf = requestAnimationFrame(draw);
	}

	let doodad: DoodadBuffer | null = null;
	let clip: Clip | null = null;

	// Frames drawn in the last second. The map draws on demand, so it reads 0 when nothing changes.
	let frameTimes: number[] = [];
	let fps = $state(0);
	let loadInfo = $state("");
	$effect(() => {
		const timer = setInterval(() => {
			const now = performance.now();
			frameTimes = frameTimes.filter((time) => now - time < 1000);
			fps = frameTimes.length;
			const id = map.activeId;
			const stats = id !== null ? geos.get(id)?.stats() : undefined;
			loadInfo = stats?.count
				? `${stats.count} req/s · ${Math.round(stats.total)} ms (Go ${stats.build.toFixed(1)} ms)`
				: "";
		}, FPS_POLL_MS);
		return () => clearInterval(timer);
	});

	const markers = $derived(markersOf(map.active));
	/** Plain copy for the render loop: proxy reads per chunk and tile add up. */
	const viewOptions = $derived($state.snapshot(map.view));

	function draw() {
		raf = 0;
		frameTimes.push(performance.now());
		const id = map.activeId;
		if (!renderer || id === null || !map.items || !width) return;
		const cam = map.cam;
		const tileSize = spriteSize();
		const dpr = window.devicePixelRatio || 1;
		const scale = cam.zoom * dpr;
		const { ghosts, rects } = computePreview({
			drag,
			hover: map.hover,
			floor: map.floor,
			tool: map.tool,
			brush: map.brush,
			erase: modifiers.ctrl,
			pasting: map.pasting,
			clip,
			doodad,
			size: map.size,
			shape: map.shape,
			fill: map.fill,
			creatures: map.palette?.creatures,
			direction: map.direction,
			wallPieces,
		});
		if (completion) {
			for (const part of completion.parts) {
				ghosts.push({ x: part.pos.x, y: part.pos.y, z: part.pos.z, ids: [part.item] });
				rects.push({
					x0: part.pos.x,
					y0: part.pos.y,
					x1: part.pos.x,
					y1: part.pos.y,
					z: part.pos.z,
					...PREVIEW_COLORS.singleTile,
				});
			}
		}
		let result;
		try {
			result = renderer.render({
				width,
				height,
				spriteSize: tileSize,
				camX: cam.x,
				camY: cam.y,
				scale,
				floor: cam.floor,
				chunks: store(id),
				geo: geoOf(id),
				items: map.items,
				looks,
				sprites: spriteCache,
				opts: viewOptions,
				time: performance.now(),
				house: map.brush?.kind === "house" || map.brush?.kind === "houseExit" ? (map.brush.house ?? 0) : 0,
				ghosts,
				ghostAlpha: map.pasting ? GHOST_ALPHA.paste : GHOST_ALPHA.brush,
				rects,
				markers,
				moveOffset: drag?.kind === "move" && (drag.dx || drag.dy) ? { dx: drag.dx, dy: drag.dy, dz: 0 } : null,
				hover: map.hover,
			});
		} catch (err) {
			glError = errorMessage(err);
			return;
		}
		const ctx = overlay?.getContext("2d");
		if (ctx && overlay) {
			drawLabels(ctx, overlay.width, overlay.height, result.labels, window.devicePixelRatio);
			if (collab.mapId === id)
				drawPeers(ctx, collab.others, {
					width,
					height,
					camX: cam.x,
					camY: cam.y,
					scale,
					floor: cam.floor,
					tileSize,
					pixelRatio: dpr,
				});
		}
		clearTimeout(animTimer);
		if (result.more) requestDraw();
		else if (result.pending) animTimer = window.setTimeout(requestDraw, REDRAW_DELAY.pending);
		else if (result.animated) animTimer = window.setTimeout(requestDraw, REDRAW_DELAY.animated);
		if (!result.more && !result.pending) rendered(id);
		store(id).trim((key) => (key & 15) === cam.floor);
		geoOf(id).trim((key) => Math.abs((key & 15) - cam.floor) < 4);
	}

	void loadLabelFonts().then(() => requestDraw());

	function devicePoint(event: MouseEvent): { x: number; y: number } {
		const bounds = canvas!.getBoundingClientRect();
		return {
			x: ((event.clientX - bounds.left) / bounds.width) * width,
			y: ((event.clientY - bounds.top) / bounds.height) * height,
		};
	}

	function tileAt(event: MouseEvent): Position {
		const { x, y } = devicePoint(event);
		const cam = map.cam;
		const dpr = window.devicePixelRatio || 1;
		return screenToTile(x, y, {
			width,
			height,
			camX: cam.x,
			camY: cam.y,
			scale: cam.zoom * dpr,
			floor: cam.floor,
			tileSize: spriteSize(),
		});
	}

	async function refreshDoodad() {
		const brush = map.brush;
		const id = map.activeId;
		if (!brush || brush.kind !== "doodad" || id === null || !brush.name) {
			doodad = null;
			return;
		}
		try {
			doodad = await MapService.DoodadPreview(id, brush.name, map.variation, map.size, map.shape, map.thickness);
		} catch {
			doodad = null;
		}
		requestDraw();
	}

	$effect(() => {
		void [map.brush, map.size, map.shape, map.variation, map.thickness, map.activeId, map.reroll];
		void refreshDoodad();
	});

	// The pieces the wall brush would place under the cursor (or in the
	// dragged rectangle), asked from the editor as they depend on the walls
	// around. wallPreviewKey is the request they answer.
	let wallPieces: Map<string, number[]> | null = null;
	let wallPreviewKey = "";
	let wallPreviewSeq = 0;

	function wallPreviewRequest(): DrawRequest | null {
		const brush = map.brush;
		if (map.tool !== "brush" || brush?.kind !== "wall" || !brush.name || map.pasting) return null;
		if (drag?.kind === "rect")
			return drag.erase ? null : request(brush, { rect: { from: drag.start, to: drag.cur } });
		if (!map.hover || (drag && drag.kind !== "paint")) return null;
		return request(brush, { points: [map.hover] });
	}

	async function refreshWallPreview(force = false) {
		const id = map.activeId;
		const wallRequest = id === null ? null : wallPreviewRequest();
		const key = wallRequest ? JSON.stringify([id, wallRequest]) : "";
		if (!force && key === wallPreviewKey) return;
		wallPreviewKey = key;
		const seq = ++wallPreviewSeq;
		if (!wallRequest || id === null) {
			wallPieces = null;
			return;
		}
		let tiles;
		try {
			tiles = await MapService.WallPreview(id, wallRequest);
		} catch {
			tiles = null;
		}
		if (seq !== wallPreviewSeq) return;
		wallPieces = new Map((tiles ?? []).map((tile) => [tileKey(tile.pos), tile.items ?? []]));
		requestDraw();
	}

	$effect(() => {
		void [map.brush, map.tool, map.size, map.activeId, map.pasting];
		void refreshWallPreview();
	});

	$effect(() => {
		if (map.pasting) {
			void MapService.Clipboard().then((clipboard) => {
				clip = clipboard;
				requestDraw();
			});
		} else clip = null;
	});

	const modifiers = { ctrl: false, shift: false, alt: false };
	let spaceHeld = $state(false);

	let drag: MapDrag = null;

	function request(brush: BrushSel, extra: Partial<DrawRequest>): DrawRequest {
		return {
			kind: brush.kind,
			name: brush.name ?? "",
			item: brush.item ?? 0,
			house: brush.house ?? 0,
			waypoint: brush.waypoint ?? "",
			creature: brush.creature ?? "",
			npc: !!brush.npc,
			spawnTime: map.spawnTime,
			direction: map.direction,
			flag: brush.flag ?? 0,
			zone: brush.zone ?? 0,
			doorType: brush.doorType ?? "",
			points: [],
			size: map.size,
			shape: map.shape,
			erase: false,
			alt: false,
			fill: false,
			rect: null,
			variation: map.variation,
			thickness: map.thickness,
			stroke: 0,
			...extra,
		};
	}

	async function send(drawRequest: DrawRequest) {
		const change = await edit((id) => MapService.Draw(id, drawRequest));
		if (change && map.brush?.kind === "doodad" && !drawRequest.erase) void refreshDoodad();
		return change;
	}

	async function flushPaint() {
		if (drag?.kind !== "paint" || drag.inflight || !drag.pending.length || !map.brush) return;
		const paint = drag;
		const points = paint.pending.splice(0);
		paint.inflight = true;
		await send(request(map.brush, { points, erase: paint.erase, alt: paint.alt, stroke: paint.stroke }));
		paint.inflight = false;
		if (paint.pending.length) void flushPaint();
	}

	let strokeSeq = Date.now();

	function onpointerdown(event: PointerEvent) {
		if (map.activeId === null) return;
		// Leave text fields first: an unsaved edit must reach its item before another tile is inspected.
		(document.activeElement as HTMLElement | null)?.blur();
		canvas!.setPointerCapture(event.pointerId);
		readModifiers(event);
		if (completion && event.button === 0) setCompletion(null);
		const tile = tileAt(event);
		if (event.button === 1 || event.button === 2 || (event.button === 0 && spaceHeld)) {
			event.preventDefault();
			drag = {
				kind: "pan",
				x: event.clientX,
				y: event.clientY,
				camX: map.cam.x,
				camY: map.cam.y,
				button: event.button,
				moved: false,
			};
			return;
		}
		if (event.button !== 0) return;
		if (map.pick) {
			const pick = map.pick;
			map.pick = null;
			pick.done(tile);
			return;
		}
		if (map.pasting) {
			void edit((id) => MapService.Paste(id, tile)).then(() => {
				if (!event.shiftKey) map.pasting = false;
			});
			return;
		}
		if (modifiers.ctrl && modifiers.alt) {
			void pickBrush(tile);
			return;
		}
		if (map.tool === "select") {
			const tileData = store(map.activeId).peekTile(tile.x, tile.y, tile.z);
			const pressedAt = { x: event.clientX, y: event.clientY };
			if (modifiers.shift) {
				drag = {
					kind: "box",
					start: tile,
					cur: tile,
					add: modifiers.ctrl,
					remove: modifiers.alt,
					px: pressedAt,
					started: true,
				};
			} else if (modifiers.ctrl) {
				void edit((id) => MapService.SelectAt(id, tile, true, map.view.creatures, map.view.spawns));
			} else if (tileData && tileData.flags & TileFlags.selected) {
				drag = { kind: "move", start: tile, dx: 0, dy: 0 };
			} else {
				drag = {
					kind: "box",
					start: tile,
					cur: tile,
					add: false,
					remove: false,
					px: pressedAt,
					started: false,
				};
			}
			mapCommands.inspect(tile);
			requestDraw();
			return;
		}
		const brush = map.brush;
		if (!brush) {
			map.side = "library";
			toast("Pick something to draw with in the library first.");
			return;
		}
		if (map.fill && brush.kind === "ground") {
			void send(request(brush, { points: [tile], fill: true, erase: false }));
			return;
		}
		if (modifiers.shift && AREA_BRUSH_KINDS.has(brush.kind)) {
			drag = { kind: "rect", start: tile, cur: tile, erase: modifiers.ctrl, alt: modifiers.alt };
			requestDraw();
			return;
		}
		const smear = SMEAR_BRUSH_KINDS.has(brush.kind) || (brush.kind === "doodad" && !!map.palette);
		if (smear) {
			paintStart = tile;
			drag = {
				kind: "paint",
				last: tile,
				stroke: ++strokeSeq,
				pending: [tile],
				erase: modifiers.ctrl,
				alt: modifiers.alt,
				inflight: false,
			};
			void flushPaint();
		} else {
			const erase = modifiers.ctrl;
			const stroke = ++strokeSeq;
			void send(request(brush, { points: [tile], erase, alt: modifiers.alt, stroke })).then((change) => {
				if (change && !erase) offerCompletions(brush, tile, stroke);
			});
		}
	}

	function readModifiers(event: MouseEvent | KeyboardEvent) {
		modifiers.ctrl = event.ctrlKey || event.metaKey;
		modifiers.shift = event.shiftKey;
		modifiers.alt = event.altKey;
	}

	function onpointermove(event: PointerEvent) {
		readModifiers(event);
		if (map.activeId === null) return;
		if (drag?.kind === "pan") {
			const dpr = window.devicePixelRatio || 1;
			const bounds = canvas!.getBoundingClientRect();
			const worldPerCssPixel = width / bounds.width / (map.cam.zoom * dpr);
			const dx = (event.clientX - drag.x) * worldPerCssPixel;
			const dy = (event.clientY - drag.y) * worldPerCssPixel;
			if (Math.abs(event.clientX - drag.x) + Math.abs(event.clientY - drag.y) > DRAG_THRESHOLD.pan)
				drag.moved = true;
			setCam(map.activeId, { x: drag.camX - dx, y: drag.camY - dy });
			requestDraw();
			return;
		}
		pointer = { x: event.clientX, y: event.clientY };
		const tile = tileAt(event);
		const changed = !map.hover || map.hover.x !== tile.x || map.hover.y !== tile.y || map.hover.z !== tile.z;
		if (changed) {
			map.hover = tile;
			updateHoverText(tile);
			sendPresence(map.activeId, tile);
		}
		if (drag?.kind === "paint" && changed) {
			drag.pending.push(...bresenhamLine(drag.last, tile));
			drag.last = tile;
			void flushPaint();
		} else if ((drag?.kind === "rect" || drag?.kind === "box") && changed) {
			drag.cur = tile;
			const travel =
				drag.kind === "box" ? Math.abs(event.clientX - drag.px.x) + Math.abs(event.clientY - drag.px.y) : 0;
			if (drag.kind === "box" && !drag.started && travel > DRAG_THRESHOLD.selectionBox) drag.started = true;
		} else if (drag?.kind === "move" && changed) {
			drag.dx = tile.x - drag.start.x;
			drag.dy = tile.y - drag.start.y;
		}
		if (changed || drag) {
			void refreshWallPreview();
			requestDraw();
		}
	}

	function onpointerup(event: PointerEvent) {
		const ended = drag;
		drag = null;
		if (map.activeId === null || !ended) return;
		const tile = tileAt(event);
		if (ended.kind === "pan") {
			if (!ended.moved && ended.button === 2) {
				// A right click drops the brush (or paste, or pick) back to the
				// selection; the menu opens only in selection mode.
				if (map.pick) map.pick = null;
				else if (map.pasting) map.pasting = false;
				else if (map.tool === "brush") map.tool = "select";
				else void showMenu(event, tile);
			}
		} else if (ended.kind === "paint" && !ended.erase && map.brush && samePos(paintStart, ended.last)) {
			const brush = map.brush;
			// The last request of the stroke may still be on its way.
			void waitPaint(ended).then(() => offerCompletions(brush, ended.last, ended.stroke));
		} else if (ended.kind === "rect" && map.brush) {
			void send(
				request(map.brush, {
					rect: { from: ended.start, to: ended.cur },
					erase: ended.erase,
					alt: ended.alt,
					stroke: ++strokeSeq,
				}),
			);
		} else if (ended.kind === "box") {
			if (ended.started) {
				void edit((id) =>
					MapService.SelectRect(
						id,
						{ from: ended.start, to: ended.cur },
						selectionFloors(),
						ended.add,
						ended.remove,
						true,
					),
				);
			} else {
				void edit((id) => MapService.SelectAt(id, tile, false, map.view.creatures, map.view.spawns));
			}
		} else if (ended.kind === "move") {
			if (ended.dx || ended.dy) void edit((id) => MapService.MoveSelection(id, ended.dx, ended.dy, 0));
		}
		requestDraw();
	}

	function selectionFloors(): string {
		return map.view.lowerFloors && modifiers.alt ? "lower" : "current";
	}

	function onwheel(event: WheelEvent) {
		event.preventDefault();
		if (map.activeId === null) return;
		const dir = event.deltaY < 0 ? 1 : -1;
		if (event.ctrlKey || event.metaKey) {
			mapCommands.floor(map.floor + dir);
		} else if (event.altKey) {
			map.size = clamp(map.size + dir, 0, MAX_BRUSH_SIZE);
		} else if (event.shiftKey) {
			mapCommands.pan(-dir * WHEEL_PAN_TILES, 0);
		} else {
			const { x, y } = devicePoint(event);
			mapCommands.zoom(dir, { x, y, w: width, h: height });
		}
		requestDraw();
	}

	function onkey(event: KeyboardEvent) {
		const was = { ...modifiers };
		readModifiers(event);
		if (
			event.type === "keydown" &&
			event.key === "Tab" &&
			!event.ctrlKey &&
			!event.altKey &&
			!event.metaKey &&
			!isTyping(event) &&
			map.mode === "map" &&
			!map.dialog &&
			!app.dialog &&
			map.hover
		) {
			event.preventDefault();
			cycleVariant(event.shiftKey ? -1 : 1);
		}
		if (event.code === "Space" && !isTyping(event)) {
			spaceHeld = event.type === "keydown";
			if (map.mode === "map" && map.activeId !== null) event.preventDefault();
		}
		if (was.ctrl !== modifiers.ctrl || was.shift !== modifiers.shift) requestDraw();
	}

	// Tab swaps the top item of the tile under the cursor (the ground when
	// only borders lie on it) for the next item of its family. The family of
	// the first item is kept while stepping, and the swaps of one tile are one
	// undo step.
	let cycle: { key: string; family: number[]; at: number; stroke: number } | null = null;
	let cycleSteps = 0;
	let cycling = false;
	let variantHint = $state("");
	let variantHintTimer = 0;
	const VARIANT_HINT_MS = 1500;

	function swapTarget(tile: Position): { index: number; id: number } | null {
		const id = map.activeId;
		const items = map.items;
		if (id === null || !items) return null;
		const tileData = store(id).peekTile(tile.x, tile.y, tile.z);
		if (!tileData || !tileData.ids.length) return null;
		const ground = tileData.flags & TileFlags.ground ? 1 : 0;
		for (let i = tileData.ids.length - 1; i >= ground; i--) {
			if (items.top[tileData.ids[i]] !== TOP_ORDER.border) return { index: i - ground, id: tileData.ids[i] };
		}
		return ground ? { index: -1, id: tileData.ids[0] } : null;
	}

	function showVariantHint(text: string) {
		variantHint = text;
		clearTimeout(variantHintTimer);
		variantHintTimer = window.setTimeout(() => (variantHint = ""), VARIANT_HINT_MS);
	}

	function cycleVariant(step: number) {
		cycleSteps += step;
		if (!cycling) void runCycle();
	}

	async function runCycle() {
		cycling = true;
		try {
			while (cycleSteps !== 0) {
				const step = cycleSteps;
				cycleSteps = 0;
				const id = map.activeId;
				const tile = map.hover;
				const target = tile && swapTarget(tile);
				if (id === null || !tile || !target) return;
				const key = `${id}:${tile.x}:${tile.y}:${tile.z}:${target.index}`;
				if (!cycle || cycle.key !== key || !cycle.family.includes(target.id)) {
					const family = (await MapService.Variants(id, target.id)) ?? [];
					if (family.length < 2) {
						showVariantHint(`${map.items?.name(target.id) ?? target.id}: no variants`);
						return;
					}
					cycle = { key, family, at: 0, stroke: ++strokeSeq };
				}
				const length = cycle.family.length;
				cycle.at = (((cycle.at + step) % length) + length) % length;
				const next = cycle.family[cycle.at];
				const stroke = cycle.stroke;
				const change = await edit((mapId) =>
					MapService.SwapItem(mapId, { pos: tile, index: target.index, path: [] }, next, stroke),
				);
				if (!change) return;
				showVariantHint(`${cycle.at + 1}/${length} · ${map.items?.name(next) ?? next}`);
			}
		} finally {
			cycling = false;
			cycleSteps = 0;
		}
	}

	// Placing one part of an object made of several items (a raw item, on
	// one tile) shows the other parts as the map has them, as ghosts: Enter
	// adds them to the same undo step, anything else drops them.
	let completion: { parts: PlacedItem[]; stroke: number } | null = null;
	let completionShown = $state(false);
	let paintStart: Position | null = null;

	function setCompletion(next: typeof completion) {
		completion = next;
		completionShown = !!next;
		requestDraw();
	}

	async function waitPaint(paint: { inflight: boolean; pending: Position[] }) {
		while (paint.inflight || paint.pending.length) await new Promise((resolve) => setTimeout(resolve, 20));
	}

	async function offerCompletions(brush: BrushSel, tile: Position, stroke: number) {
		const id = map.activeId;
		if (id === null || brush.kind !== "raw" || !brush.item || map.size !== 0) return;
		try {
			const parts = (await MapService.Completions(id, tile, brush.item)) ?? [];
			if (parts.length && map.activeId === id) setCompletion({ parts, stroke });
		} catch {
			// Completions are a hint: without them nothing changes.
		}
	}

	async function acceptCompletion() {
		const accepted = completion;
		setCompletion(null);
		if (accepted) await edit((id) => MapService.PlaceItems(id, accepted.parts, accepted.stroke));
	}

	// While the ghosts show, Enter and Esc are theirs, before the map
	// shortcuts (Esc would also drop the brush).
	$effect(() => {
		if (!completionShown) return;
		const onkeydown = (event: KeyboardEvent) => {
			if (isTyping(event) || (event.key !== "Enter" && event.key !== "Escape")) return;
			event.preventDefault();
			event.stopPropagation();
			if (event.key === "Enter") void acceptCompletion();
			else setCompletion(null);
		};
		window.addEventListener("keydown", onkeydown, true);
		return () => window.removeEventListener("keydown", onkeydown, true);
	});

	// The suggestion popup opens at the pointer.
	let pointer = { x: 0, y: 0 };
	let suggestAnchor = $state({ x: 0, y: 0 });
	$effect(() => {
		if (map.suggest) suggestAnchor = { x: toCss(pointer.x), y: toCss(pointer.y) };
	});

	function placeSuggestion(brush: BrushSel, tile: Position) {
		const stroke = ++strokeSeq;
		void send(request(brush, { points: [tile], size: 0, stroke })).then((change) => {
			if (change) offerCompletions(brush, tile, stroke);
		});
	}

	function updateHoverText(tile: Position) {
		const id = map.activeId;
		const items = map.items;
		if (id === null || !items) return;
		hoverText = describeTile(
			tile,
			store(id).peekTile(tile.x, tile.y, tile.z),
			(itemId) => items.name(itemId),
			map.active?.houses,
		);
	}

	/** The brushes and items of a tile to pick from (the tile chunks do not
	 * know which brush owns an item). */
	async function picksAt(id: number, tile: Position): Promise<TilePicks> {
		try {
			return tilePicks(await MapService.Tile(id, tile));
		} catch (err) {
			toast(errorMessage(err), "error");
			return tilePicks(null);
		}
	}

	async function pickBrush(tile: Position) {
		const id = map.activeId;
		if (id === null) return;
		const pick = (await picksAt(id, tile)).click;
		if (pick && map.activeId === id) usePick(pick);
	}

	function ondblclick(event: MouseEvent) {
		const id = map.activeId;
		if (map.tool !== "select" || id === null) return;
		const tile = tileAt(event);
		const tileData = store(id).peekTile(tile.x, tile.y, tile.z);
		const readable = readableIndex(tileData);
		if (readable >= 0) return openText(tile, readable);
		const creature = map.view.creatures ? tileData?.creatures?.at(-1) : undefined;
		if (creature) {
			useCreature(creature);
			toast(`Brush: ${creature.name}`);
		} else mapCommands.inspect(tile);
	}

	async function showMenu(event: MouseEvent, tile: Position) {
		const id = map.activeId;
		if (id === null) return;
		const picks = await picksAt(id, tile);
		if (map.activeId !== id) return;
		const tileData = store(id).peekTile(tile.x, tile.y, tile.z);
		const entries: MenuEntry[] = mapContextMenu(tile, tileData ?? null, picks);
		openContextMenu(event, entries);
	}

	onMount(() => {
		try {
			renderer = new MapRenderer(canvas!);
		} catch (err) {
			glError = errorMessage(err);
		}
		const resizeObserver = new ResizeObserver((entries) => {
			const entry = entries[0];
			const box = entry.devicePixelContentBoxSize?.[0];
			const dpr = window.devicePixelRatio || 1;
			const newWidth = Math.max(1, Math.round(box ? box.inlineSize : entry.contentRect.width * dpr));
			const newHeight = Math.max(1, Math.round(box ? box.blockSize : entry.contentRect.height * dpr));
			if (newWidth === width && newHeight === height) return;
			width = newWidth;
			height = newHeight;
			// Resizing clears the canvases; draw now (observers run before the
			// browser paints) instead of on the next frame, or the map blinks.
			canvas!.width = width;
			canvas!.height = height;
			overlay!.width = width;
			overlay!.height = height;
			cancelAnimationFrame(raf);
			draw();
		});
		resizeObserver.observe(host!);
		const offChange = onMapChange((id, change) => {
			if (completion) setCompletion(null);
			stores.get(id)?.invalidate(change.all ? null : (change.chunks ?? []), change.info?.rev ?? 0);
			geos.get(id)?.invalidate(change.all ? null : (change.chunks ?? []));
			if (id === map.activeId) {
				void refreshWallPreview(true);
				requestDraw();
			}
		});
		const offSprites = spriteCache.onInvalidate((ids) => {
			renderer?.invalidateSprites(ids);
			requestDraw();
		});
		return () => {
			resizeObserver.disconnect();
			offChange();
			offSprites();
			cancelAnimationFrame(raf);
			clearTimeout(animTimer);
			renderer?.dispose();
			renderer = null;
		};
	});

	$effect(() => {
		void [
			map.activeId,
			map.cam.x,
			map.cam.y,
			map.cam.zoom,
			map.cam.floor,
			map.dataRev,
			map.tool,
			map.brush,
			map.size,
			map.shape,
			map.fill,
			map.pasting,
			map.active?.houses,
			map.active?.waypoints,
			map.active?.towns,
		];
		void viewOptions;
		requestDraw();
	});

	// The cursors of the other mappers of a shared map.
	$effect(() => {
		void collab.others;
		requestDraw();
	});

	// Object edits change items and sprites: reload their appearances.
	// Marked items are drawn into the geometry too.
	$effect(() => {
		void app.rev;
		void map.items;
		void map.settings?.markedItems;
		looks.clear();
		for (const geoStore of geos.values()) geoStore.invalidate(null);
		requestDraw();
	});

	$effect(() => {
		const ids = new Set(map.maps.map((open) => open.id));
		for (const id of [...stores.keys()]) {
			if (!ids.has(id)) {
				stores.delete(id);
				geos.delete(id);
			}
		}
	});
</script>

<svelte:window onkeydown={onkey} onkeyup={onkey} onblur={() => ((spaceHeld = false), (drag = null))} />

<div class="host" bind:this={host} class:pan={spaceHeld} class:brush={map.tool === "brush" || !!map.pick}>
	<canvas
		class="map-gl"
		bind:this={canvas}
		{onpointerdown}
		{onpointermove}
		{onpointerup}
		onpointerleave={() => ((map.hover = null), (hoverText = ""), sendPresence(map.activeId, null), requestDraw())}
		{onwheel}
		oncontextmenu={(event) => event.preventDefault()}
		{ondblclick}
	></canvas>
	<canvas class="labels" bind:this={overlay}></canvas>
	<FloorLadder />
	<ZoomControl />
	<SelectionBar />
	{#if map.suggest}
		<SuggestPopup tile={map.suggest} x={suggestAnchor.x} y={suggestAnchor.y} place={placeSuggestion} />
	{/if}
	{#if completionShown}
		<div class="varianthint">Enter adds the rest of the object · Esc drops it</div>
	{:else if variantHint}
		<div class="varianthint">{variantHint}</div>
	{/if}
	{#if map.pick}
		<div class="pickhint">{map.pick.label} · Esc cancels</div>
	{:else if map.pasting}
		<div class="pickhint">Click to paste · Shift+click pastes again · Esc cancels</div>
	{/if}
	{#if map.active?.tiles === 0 && !map.pick && !map.pasting && !glError}
		<div class="emptyhint t-label">
			{map.brush
				? "Click or drag here to draw."
				: "This map is empty. Pick a brush or an item on the left, then click or drag here to draw."}
		</div>
	{/if}
	{#if map.settings?.showFps !== false}
		<div class="fps t-label">{fps} FPS{loadInfo ? ` · ${loadInfo}` : ""}</div>
	{/if}
	{#if glError}
		<div class="err t-label">The map cannot be drawn: {glError}</div>
	{/if}
</div>

<style>
	.host {
		position: relative;
		flex: 1;
		min-width: 0;
		min-height: 0;
		overflow: hidden;
		background: #000;
		cursor: default;
	}
	.host.brush {
		cursor: crosshair;
	}
	.host.pan {
		cursor: grab;
	}
	canvas {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		display: block;
	}
	.labels {
		pointer-events: none;
	}
	.varianthint {
		position: absolute;
		bottom: 28px;
		left: 50%;
		transform: translateX(-50%);
		padding: 3px 10px;
		background: rgba(0, 0, 0, 0.75);
		border: 1px solid var(--gold);
		color: var(--gold);
		pointer-events: none;
	}
	.pickhint {
		position: absolute;
		top: 6px;
		left: 50%;
		transform: translateX(-50%);
		padding: 3px 10px;
		background: rgba(0, 0, 0, 0.75);
		border: 1px solid var(--gold);
		color: var(--gold);
		pointer-events: none;
	}
	.emptyhint {
		position: absolute;
		top: 50%;
		left: 50%;
		transform: translate(-50%, -50%);
		max-width: 320px;
		text-align: center;
		pointer-events: none;
	}
	.fps {
		position: absolute;
		left: 6px;
		top: 6px;
		padding: 1px 5px;
		background: rgba(0, 0, 0, 0.6);
		pointer-events: none;
		font-variant-numeric: tabular-nums;
	}
	.err {
		position: absolute;
		inset: 0;
		display: grid;
		place-items: center;
		padding: 20px;
		text-align: center;
	}
</style>
