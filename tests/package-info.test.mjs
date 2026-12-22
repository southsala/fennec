import test from "node:test";
import assert from "node:assert/strict";
import { setImmediate as settle } from "node:timers/promises";
import { createPackageInfoCache } from "../src/features/packages/package-info-cache.ts";

test("show saved details first, refresh on every reopen and keep them on failure", async () => {
  const cache = createPackageInfoCache();
  const live = Promise.withResolvers();
  const seen = [];
  cache.subscribe("pkg", () => seen.push(cache.get("pkg").description));
  const restore = async () => ({ description: "saved" });
  const first = cache.refresh("pkg", restore, () => live.promise);
  await settle();
  assert.deepEqual(seen, ["saved"]);
  live.resolve({ description: "first" });
  await first;
  await cache.refresh("pkg", restore, async () => ({ description: "second" }));
  await assert.rejects(
    cache.refresh("pkg", restore, async () => {
      throw new Error("offline");
    }),
    /offline/,
  );
  assert.deepEqual(seen, ["saved", "first", "second"]);
  assert.equal(cache.get("pkg").description, "second");
});

test("a late disk read cannot overwrite fresh data", async () => {
  const cache = createPackageInfoCache();
  const disk = Promise.withResolvers();
  await cache.refresh(
    "pkg",
    () => disk.promise,
    async () => ({ author: "new" }),
  );
  disk.resolve({ author: "old" });
  await settle();
  assert.equal(cache.get("pkg").author, "new");
});
