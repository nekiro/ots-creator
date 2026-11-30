<script lang="ts">
	import { errorMessage } from "../../lib/api";
	import { toast } from "../../lib/state/app.svelte";
	import { plural } from "../../lib/util/format";
	import { MapService, type CreatureType } from "../../lib/map/data/api";
	import { goTo, mapCommands } from "../../lib/map/view/commands";
	import { edit, map } from "../../lib/map/state.svelte";
	import Icon from "../../lib/ui/Icon.svelte";
	import MiniWindow from "../../lib/ui/MiniWindow.svelte";
	import Select from "../../lib/ui/Select.svelte";
	import VirtualRows from "../../lib/ui/VirtualRows.svelte";
	import ItemIcon from "./ItemIcon.svelte";
	import ItemPicker from "./ItemPicker.svelte";

	/** Height chosen with the splitter below the panel; null fits the results. */
	let { height = null }: { height?: number | null } = $props();

	const KINDS = [
		{ value: "", label: "Any item" },
		{ value: "unique", label: "With a unique id" },
		{ value: "action", label: "With an action id" },
		{ value: "container", label: "Containers" },
		{ value: "writeable", label: "With text" },
		{ value: "teleport", label: "Teleports" },
		{ value: "door", label: "Doors" },
		{ value: "duplicate", label: "Same item twice on a tile" },
	];

	let ids = $state<number[]>([]);
	/** Creatures picked like the items: found by their whole name. */
	let creatures = $state<CreatureType[]>([]);
	let pick = $state(0);
	let name = $state("");
	let kind = $state("");
	let actionId = $state("");
	let uniqueId = $state("");
	let inSelection = $state(false);
	let containers = $state(true);
	let replaceOpen = $state(false);
	let target = $state(0);
	let busy = $state(false);
	let current = $state(-1);

	let rows = $state<{ reveal: (index: number) => void }>();
	const rowCount = $derived(map.results?.items.length ?? 0);
	/** What every found item is when all are the same: said once over the list, not on every row. */
	const sameLabel = $derived.by(() => {
		const items = map.results?.items ?? [];
		if (items.length < 2) return "";
		const label = items[0].label;
		return items.every((item) => item.label === label) ? label : "";
	});

	$effect(() => {
		const preset = map.findPreset;
		if (!preset) return;
		map.findPreset = null;
		if (preset.ids?.length) {
			ids = [...preset.ids];
			creatures = [];
			name = "";
		}
		inSelection = !!preset.inSelection && !!map.active?.selection;
		if (preset.replace) replaceOpen = true;
		if (preset.ids?.length && !preset.replace) void find();
	});

	const results = $derived(map.results);
	// A new list (a search or an agent's) starts before its first row.
	$effect.pre(() => {
		void map.results;
		current = -1;
	});
	const picked = $derived(ids.length > 0 || creatures.length > 0);
	const canFind = $derived(picked || !!name.trim() || !!kind || !!Number(actionId) || !!Number(uniqueId));

	function addId(id: number) {
		if (id && !ids.includes(id)) ids = [...ids, id];
		pick = 0;
	}

	function addCreature(creature: CreatureType) {
		if (!creatures.some((other) => other.name === creature.name)) creatures = [...creatures, creature];
	}

	async function find() {
		if (map.activeId === null || !canFind) return;
		busy = true;
		try {
			const found = await MapService.Find(map.activeId, {
				ids,
				creatureNames: creatures.map((creature) => creature.name),
				name: picked ? "" : name.trim(),
				kind,
				actionId: Number(actionId) || 0,
				uniqueId: Number(uniqueId) || 0,
				inSelection,
				containers,
				creatures: true,
				limit: 5000,
			});
			const pickedCount = ids.length + creatures.length;
			const title = pickedCount
				? pickedCount === 1
					? (creatures[0]?.name ?? map.items?.name(ids[0]) ?? "Found")
					: ids.length && creatures.length
						? `${pickedCount} items and creatures`
						: creatures.length
							? `${pickedCount} creatures`
							: `${pickedCount} items`
				: name
					? `“${name}”`
					: (KINDS.find((option) => option.value === kind)?.label ?? "Found");
			map.results = {
				title,
				more: found.more,
				items: (found.results ?? [])
					.filter((result) => !!result)
					.map((result) => ({
						pos: result.pos,
						label: result.creature ? result.name : `${result.name} (${result.id})`,
						detail: result.detail,
					})),
			};
			current = -1;
		} catch (err) {
			toast(errorMessage(err), "error");
		} finally {
			busy = false;
		}
	}

	function show(index: number) {
		const result = results?.items[index];
		if (!result) return;
		current = index;
		rows?.reveal(index);
		goTo(result.pos);
		mapCommands.inspect(result.pos);
	}

	async function replace(remove: boolean) {
		if (!ids.length || (!remove && !target)) return;
		const change = await edit((id) =>
			MapService.Replace(
				id,
				ids,
				ids.map(() => (remove ? 0 : target)),
				inSelection,
			),
		);
		if (!change) return;
		toast(`${plural(change.count, "item")} ${remove ? "removed" : "replaced"}. Ctrl+Z undoes it.`, "success");
		map.results = null;
		if (!remove) ids = [target];
	}

	function close() {
		map.findOpen = false;
		map.results = null;
	}
</script>

<MiniWindow title="Find on the map" class={height ? "find sized" : "find"} style={height ? `height:${height}px` : ""}>
	{#snippet actions()}
		<button class="t-icon-btn" title="Close (Esc)" onclick={close}><Icon name="close" /></button>
	{/snippet}
	<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
	<div class="body" role="search" onkeydown={(event) => event.key === "Escape" && (event.stopPropagation(), close())}>
		<div class="m-form">
			<ItemPicker
				bind:value={pick}
				placeholder={picked ? "Add another item or creature…" : "Item or creature name, or item id…"}
				onchange={addId}
				oncreature={addCreature}
			/>
			{#if picked}
				<div class="chips">
					{#each creatures as creature (creature.name)}
						<span class="chip" title={creature.npc ? "NPC" : "Monster"}
							><ItemIcon
								outfit={creature.outfit.lookItem ? 0 : creature.outfit.lookType}
								id={creature.outfit.lookItem}
								size={18}
							/><span class="cn">{creature.name}</span><button
								class="x"
								title="Remove"
								onclick={() => (creatures = creatures.filter((other) => other.name !== creature.name))}
								><Icon name="close" size={10} /></button
							></span
						>
					{/each}
					{#each ids as id}
						<span class="chip" title={String(id)}
							><ItemIcon {id} size={18} /><span class="cn">{map.items?.name(id)}</span><button
								class="x"
								title="Remove"
								onclick={() => (ids = ids.filter((other) => other !== id))}
								><Icon name="close" size={10} /></button
							></span
						>
					{/each}
				</div>
			{:else}
				<input
					class="t-input"
					placeholder="…or any item or creature whose name contains"
					bind:value={name}
					onkeydown={(event) => event.key === "Enter" && find()}
				/>
			{/if}
			<details>
				<summary class="t-label">More conditions{kind || actionId || uniqueId ? " (set)" : ""}</summary>
				<div class="m-form inner">
					<div class="m-field">
						<span class="m-lbl">Kind</span><Select
							grow
							value={kind}
							options={KINDS}
							onchange={(value) => (kind = value)}
						/>
					</div>
					<div class="m-field">
						<span class="m-lbl">Action id</span><input
							class="t-input n"
							placeholder="any"
							bind:value={actionId}
						/>
						<span class="t-label">Unique</span><input
							class="t-input n"
							placeholder="any"
							bind:value={uniqueId}
						/>
					</div>
					<label class="row"
						><input class="t-check" type="checkbox" bind:checked={containers} />Look inside containers</label
					>
				</div>
			</details>
			<div class="row">
				<div class="m-seg scope">
					<button class:on={!inSelection} onclick={() => (inSelection = false)}>Whole map</button>
					<button
						class:on={inSelection}
						disabled={!map.active?.selection}
						title={map.active?.selection ? "" : "Select an area first"}
						onclick={() => (inSelection = true)}>Selection</button
					>
				</div>
				<button class="t-btn primary" disabled={busy || !canFind} onclick={find}>Find</button>
			</div>
		</div>

		{#if results}
			<div class="m-sect">
				{#if results.agent}
					<span class="agent" title="Listed by the AI agent"
						>{results.title || "Agent"} · {results.items.length.toLocaleString()}{results.more
							? "+"
							: ""}</span
					>
				{:else}
					{results.items.length.toLocaleString()}{results.more ? "+" : ""} found{sameLabel
						? ` · ${sameLabel}`
						: ""}
				{/if}
				<span class="grow"></span>
				{#if results.items.length}
					<button
						class="t-icon-btn"
						title="Previous"
						onclick={() => show((current - 1 + results.items.length) % results.items.length)}
						><Icon name="arrowN" /></button
					>
					<button class="t-icon-btn" title="Next" onclick={() => show((current + 1) % results.items.length)}
						><Icon name="arrowS" /></button
					>
					<button
						class="t-icon-btn"
						title="Select all found tiles"
						onclick={() =>
							edit((id) =>
								MapService.SelectTiles(
									id,
									results.items.map((result) => result.pos),
									false,
								),
							)}><Icon name="check" /></button
					>
				{/if}
			</div>
			<div class="results t-panel">
				{#if rowCount}
					<VirtualRows bind:this={rows} items={results.items}>
						{#snippet row(result, i)}
							<button class="m-row res" class:on={i === current} onclick={() => show(i)}>
								<span class="rp">{result.pos.x}, {result.pos.y}, {result.pos.z}</span>
								<span class="m-name">{sameLabel ? "" : result.label}</span>
								{#if result.detail}<span class="m-meta">{result.detail}</span>{/if}
							</button>
						{/snippet}
					</VirtualRows>
				{:else}
					<div class="m-empty">Nothing found.</div>
				{/if}
			</div>
		{/if}

		<details class="replace" bind:open={replaceOpen}>
			<summary class="t-label">Replace or remove</summary>
			{#if ids.length}
				<div class="m-form inner">
					<ItemPicker bind:value={target} placeholder="Replace with…" />
					<div class="row">
						<button class="t-btn primary" disabled={!target} onclick={() => replace(false)}
							>Replace {ids.length > 1 ? "all" : ""}</button
						>
						<button class="t-btn danger" onclick={() => replace(true)}>Remove them</button>
						<span class="t-label small">{inSelection ? "in the selection" : "on the whole map"}</span>
					</div>
					<span class="t-label small">Attributes and container contents are kept.</span>
				</div>
			{:else}
				<p class="t-label small">Pick the items to replace above.</p>
			{/if}
		</details>
	</div>
</MiniWindow>

<style>
	.body {
		flex: 1;
		min-height: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
		padding: 2px;
		overflow-y: auto;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 3px;
	}
	.chip {
		display: inline-flex;
		align-items: center;
		gap: 3px;
		padding: 0 3px;
		border: 1px solid #555;
		background: rgba(0, 0, 0, 0.2);
		max-width: 100%;
	}
	.cn {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.x {
		background: none;
		border: 0;
		color: var(--text-dim);
		cursor: pointer;
		padding: 0;
		display: flex;
	}
	details summary {
		cursor: pointer;
		padding: 2px 0;
	}
	.inner {
		padding: 4px 0;
	}
	.n {
		width: 52px;
		flex: none !important;
	}
	.scope {
		flex: 1;
	}
	.results {
		flex: 1;
		min-height: 60px;
		max-height: 260px;
		overflow-y: auto;
		padding: 2px;
	}
	:global(.find.sized) .results {
		max-height: none;
	}
	.agent {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		min-width: 0;
	}
	.rp {
		color: var(--gold);
		flex: none;
		min-width: 86px;
	}
	.small {
		font-size: 12px;
		margin: 0;
	}
	.replace .t-btn,
	.row .t-btn {
		min-width: 0;
		padding: 0 8px;
	}
</style>
