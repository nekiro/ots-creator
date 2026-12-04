import { describe, expect, it } from "vitest";
import { addonCount, addonRows } from "./outfit";

describe("addonRows", () => {
	it("maps addon n to bit 1 << (n - 1) and pattern row n", () => {
		const cases: [mask: number, twoAddons: number[], fourAddons: number[]][] = [
			[0, [], []],
			[1, [1], [1]],
			[2, [2], [2]],
			[3, [1, 2], [1, 2]],
			[5, [1], [1, 3]],
			[8, [], [4]],
			[15, [1, 2], [1, 2, 3, 4]],
		];
		for (const [mask, twoAddons, fourAddons] of cases) {
			expect(addonRows(3, mask)).toEqual(twoAddons);
			expect(addonRows(5, mask)).toEqual(fourAddons);
		}
	});

	it("lists every addon row of the sprite without a mask", () => {
		expect(addonRows(0)).toEqual([]);
		expect(addonRows(1)).toEqual([]);
		expect(addonRows(3)).toEqual([1, 2]);
		expect(addonRows(5)).toEqual([1, 2, 3, 4]);
	});

	it("caps at the eight addons one byte holds", () => {
		expect(addonCount(1)).toBe(0);
		expect(addonCount(5)).toBe(4);
		expect(addonCount(20)).toBe(8);
		expect(addonRows(20, 0x1ff)).toEqual([1, 2, 3, 4, 5, 6, 7, 8]);
	});
});
