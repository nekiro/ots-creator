import { describe, expect, it } from "vitest";
import { afterMove, afterRemoval, pathKey } from "./itemPath";

const at = (index: number, ...path: number[]) => ({ index, path });

describe("pathKey", () => {
	it("tells items at different depths apart", () => {
		expect(pathKey(at(-1))).toBe("-1");
		expect(pathKey(at(1, 2, 3))).toBe("1/2/3");
	});
});

describe("afterRemoval", () => {
	it("drops the removed item and everything inside it", () => {
		expect(afterRemoval(at(1), at(1))).toBeNull();
		expect(afterRemoval(at(1, 0, 2), at(1))).toBeNull();
		expect(afterRemoval(at(1, 0, 2), at(1, 0))).toBeNull();
	});

	it("shifts later siblings and their contents", () => {
		expect(afterRemoval(at(2), at(1))).toEqual(at(1));
		expect(afterRemoval(at(2, 4), at(1))).toEqual(at(1, 4));
		expect(afterRemoval(at(1, 3, 5), at(1, 2))).toEqual(at(1, 2, 5));
	});

	it("keeps earlier siblings, parents and other containers", () => {
		expect(afterRemoval(at(0), at(1))).toEqual(at(0));
		expect(afterRemoval(at(1), at(1, 0))).toEqual(at(1));
		expect(afterRemoval(at(2, 3), at(1, 0))).toEqual(at(2, 3));
	});

	it("moves nothing when the ground is removed", () => {
		expect(afterRemoval(at(0), at(-1))).toEqual(at(0));
		expect(afterRemoval(at(-1), at(-1))).toBeNull();
		expect(afterRemoval(at(-1), at(0))).toEqual(at(-1));
	});
});

describe("afterMove", () => {
	it("follows the moved item with its contents", () => {
		expect(afterMove(at(0, 2), 0, 3)).toEqual(at(3, 2));
	});

	it("shifts the items it passed", () => {
		expect([0, 1, 2, 3].map((index) => afterMove(at(index), 0, 2).index)).toEqual([2, 0, 1, 3]);
		expect([0, 1, 2, 3].map((index) => afterMove(at(index), 2, 0).index)).toEqual([1, 2, 0, 3]);
		expect(afterMove(at(-1), 2, 0)).toEqual(at(-1));
	});
});
