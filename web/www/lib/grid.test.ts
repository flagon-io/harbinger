import assert from "node:assert/strict";
import { test } from "node:test";

import { fillerClasses, shortfall } from "./grid.ts";

test("a full last row leaves nothing to fill, a short one the cells it lacks", () => {
  assert.equal(shortfall(4, 2), 0);
  assert.equal(shortfall(3, 2), 1);
  assert.equal(shortfall(10, 5), 0);
  assert.equal(shortfall(7, 3), 2);
  assert.equal(shortfall(6, 5), 4);
});

test("the filler is hidden on phones, and spans exactly the empty cells at each breakpoint", () => {
  // Three modules in two columns from md up: one empty cell.
  assert.equal(fillerClasses(3, { md: 2 }), "hidden md:flex md:col-span-1");
  // Four in two columns: none, so it stays hidden.
  assert.equal(fillerClasses(4, { md: 2 }), "hidden md:hidden");
  // Seven areas in two, then five: one empty cell, then three.
  assert.equal(fillerClasses(7, { sm: 2, xl: 5 }), "hidden sm:flex sm:col-span-1 xl:flex xl:col-span-3");
  // Three points in two columns, then three: one empty cell, then none.
  assert.equal(fillerClasses(3, { md: 2, lg: 3 }), "hidden md:flex md:col-span-1 lg:hidden");
});

test("a grid wider than the filler supports is refused, not drawn wrong", () => {
  assert.throws(() => fillerClasses(7, { xl: 6 }));
});
