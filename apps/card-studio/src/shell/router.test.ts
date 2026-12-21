import assert from "node:assert/strict";
import { test } from "node:test";
import { navigate, subscribe, visitCount } from "./router.ts";

test("a repeat click on the place shown counts as a visit; a plain repeat does nothing", () => {
  let heard = 0;
  const stop = subscribe(() => { heard++; });
  navigate("current");
  assert.equal(heard, 1);
  navigate("current");
  assert.equal(heard, 1);
  const before = visitCount();
  navigate("current", true);
  assert.equal(heard, 2);
  assert.equal(visitCount(), before + 1);
  navigate("create", true);
  assert.equal(visitCount(), before + 1, "another place is a route change, not a visit");
  stop();
});
