// The player of the play view: outfit, level and the world light, kept in
// local storage (shared by the play window).
import { loadJson, saveJson } from "../../state/storage";
import { PLAY } from "../constants";

const PLAYER_KEY = "map:player";

export interface PlayerSettings {
	lookType: number;
	head: number;
	body: number;
	legs: number;
	feet: number;
	/** Addon mask: addon n is bit 1 << (n - 1); how many exist depends on the looktype. */
	addons: number;
	mount: number;
	mounted: boolean;
	/** Sets the speed (TFS: 220 + 2 per level above 1). */
	level: number;
	worldLight: number;
	showNames: boolean;
	showHealth: boolean;
	showMana: boolean;
	/** Walking ignores what blocks (not in the client: to look around). */
	throughWalls: boolean;
}

const DEFAULT_PLAYER: PlayerSettings = {
	lookType: 128,
	head: 78,
	body: 69,
	legs: 58,
	feet: 76,
	addons: 0,
	mount: 0,
	mounted: false,
	level: 1,
	worldLight: PLAY.dayLight,
	showNames: true,
	showHealth: true,
	showMana: true,
	throughWalls: false,
};

export const playerSettings = $state<PlayerSettings>(loadJson(PLAYER_KEY, DEFAULT_PLAYER));

$effect.root(() => {
	$effect(() => saveJson(PLAYER_KEY, { ...playerSettings }));
});
