<script lang="ts">
	import { toCss } from "../../lib/pixelscale";
	import type { CreatureType } from "../../lib/map/data/api";
	import { map } from "../../lib/map/state.svelte";
	import { portal } from "../../lib/ui/portal";
	import ItemIcon from "./ItemIcon.svelte";

	let {
		value = $bindable(0),
		placeholder = "Item name or id…",
		width = 0,
		showIcon = true,
		onchange,
		oncreature,
	}: {
		value?: number;
		placeholder?: string;
		width?: number;
		/** Hide the slot with the chosen item where picking acts at once and nothing stays chosen. */
		showIcon?: boolean;
		onchange?: (id: number) => void;
		/** Set to also suggest the creatures of the library; picking one calls it. */
		oncreature?: (creature: CreatureType) => void;
	} = $props();

	let text = $state("");
	let open = $state(false);
	let active = $state(0);
	let input: HTMLInputElement;
	let rect = $state({ left: 0, top: 0, width: 0 });

	$effect.pre(() => {
		if (!open) text = value ? String(value) : "";
	});

	type Option = { item: number; creature?: undefined } | { item?: undefined; creature: CreatureType };

	/** Library creatures whose name contains the text, those starting with it first. */
	function creatureMatches(query: string): CreatureType[] {
		const lower = query.trim().toLowerCase();
		if (!oncreature || !lower || /^\d+$/.test(lower)) return [];
		const found = (map.palette?.creatures ?? []).filter(
			(creature): creature is CreatureType => !!creature && creature.name.toLowerCase().includes(lower),
		);
		const starts = (creature: CreatureType) => creature.name.toLowerCase().startsWith(lower);
		return [...found.filter(starts), ...found.filter((creature) => !starts(creature))].slice(0, 20);
	}

	const results = $derived.by((): Option[] => {
		if (!open || !text.trim()) return [];
		return [
			...creatureMatches(text).map((creature) => ({ creature })),
			...(map.items?.search(text, 60) ?? []).map((item) => ({ item })),
		];
	});
	const name = $derived(value && map.items ? map.items.name(value) : "");

	function show() {
		const bounds = input.getBoundingClientRect();
		rect = { left: toCss(bounds.left), top: toCss(bounds.bottom), width: Math.max(toCss(bounds.width), 240) };
		open = true;
		active = 0;
	}

	function chooseOption(option: Option) {
		if (option.creature) {
			text = "";
			open = false;
			oncreature?.(option.creature);
		} else choose(option.item);
	}

	function choose(id: number) {
		value = id;
		text = String(id);
		open = false;
		onchange?.(id);
	}

	function onkeydown(event: KeyboardEvent) {
		if (event.key === "ArrowDown") {
			event.preventDefault();
			if (!open) show();
			active = Math.min(active + 1, results.length - 1);
		} else if (event.key === "ArrowUp") {
			event.preventDefault();
			active = Math.max(active - 1, 0);
		} else if (event.key === "Enter") {
			event.preventDefault();
			if (results[active] !== undefined) chooseOption(results[active]);
			else if (map.items?.has(Number(text))) choose(Number(text));
		} else if (event.key === "Escape" && open) {
			event.stopPropagation();
			open = false;
		}
	}
</script>

<svelte:window
	onmousedown={(event) =>
		open && !(event.target as HTMLElement).closest(".ipick-pop") && event.target !== input && (open = false)}
/>

<span class="ipick" style={width ? `width:${width}px` : ""}>
	{#if showIcon}<span class="t-slot sm"><ItemIcon id={value} size={28} /></span>{/if}
	<span class="col grow">
		<input
			bind:this={input}
			class="t-input"
			{placeholder}
			bind:value={text}
			onfocus={show}
			oninput={() => {
				if (!open) show();
				active = 0;
			}}
			{onkeydown}
		/>
		{#if name}<span class="nm" title={name}>{name}</span>{/if}
	</span>
</span>

{#if open && results.length}
	<div class="ipick-pop t-popup" use:portal style="left:{rect.left}px;top:{rect.top}px;width:{rect.width}px">
		{#each results as option, i (option.creature ? `c:${option.creature.name}` : option.item)}
			<button
				class="opt"
				class:active={i === active}
				onmouseenter={() => (active = i)}
				onmousedown={(event) => (event.preventDefault(), chooseOption(option))}
			>
				{#if option.creature}
					<ItemIcon
						outfit={option.creature.outfit.lookItem ? 0 : option.creature.outfit.lookType}
						id={option.creature.outfit.lookItem}
						size={24}
					/>
					<span class="on">{option.creature.name}</span>
					<span class="oid">{option.creature.npc ? "NPC" : "monster"}</span>
				{:else}
					<ItemIcon id={option.item} size={24} />
					<span class="on">{map.items?.name(option.item)}</span>
					<span class="oid">{option.item}</span>
				{/if}
			</button>
		{/each}
	</div>
{/if}

<style>
	.ipick {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		min-width: 0;
	}
	.sm {
		width: 30px;
		height: 30px;
		background-size: 30px 30px;
	}
	.nm {
		font: var(--fs-small) / 11px var(--font-small);
		color: var(--text-dim);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.ipick-pop {
		position: fixed;
		z-index: 300;
		max-height: 300px;
		overflow-y: auto;
		padding: 1px 0;
	}
	.opt {
		width: 100%;
		display: flex;
		align-items: center;
		gap: 6px;
		background: none;
		border: 0;
		color: #c0c0c0;
		font: inherit;
		text-align: left;
		padding: 1px 6px;
		cursor: pointer;
	}
	.opt.active {
		background: #ffffff1b;
		color: #f4f4f4;
	}
	.on {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.oid {
		color: var(--text-dim);
	}
</style>
