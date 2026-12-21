import assert from "node:assert/strict";
import { test } from "node:test";
import { takePending } from "./pending.ts";

const answer = (status = 200) => () => Promise.resolve(new Response("png bytes", { status }));

test("the pending picture becomes one file and is cleared before it is fetched", async () => {
  const pending = { value: "studio://hero/gallery/moon.png" };
  const taken: File[] = [];
  await takePending(pending, async file => { taken.push(file); }, url => {
    assert.equal(pending.value, "", "cleared first, so a second open never adds it again");
    assert.equal(url, "studio://hero/gallery/moon.png");
    return answer()();
  });
  assert.deepEqual(taken.map(file => [file.name, file.size]), [["moon.png", 9]]);
  await takePending(pending, async file => { taken.push(file); }, answer());
  assert.equal(taken.length, 1);
});

test("a picture that cannot be read is cleared and says so", async () => {
  const pending = { value: "studio://hero/poster.png" };
  await assert.rejects(takePending(pending, async () => assert.fail("nothing to add"), answer(404)), /404/);
  assert.equal(pending.value, "");
});
