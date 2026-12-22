import test from "node:test";
import assert from "node:assert/strict";
import {
  availableUpdates,
  signature,
  retryIndices,
  toolLabel,
  updateSequentially,
} from "../src/features/updates/updates.ts";

const host = {
  key: "host",
  managed: true,
  status: "ok",
  installs: [{ path: "npm.cmd", target: "npm.cmd", version: "1.0.0" }],
};
const wsl = { ...host, key: "wsl" };
const npm = { envId: "host", name: "npm", latest: "1.1.0" };
const linux = { ...npm, envId: "wsl:Debian" };
const checks = new Map([
  [host.key, { signature: signature(host), offer: npm }],
  [wsl.key, { signature: signature(wsl), offer: linux }],
]);

test("updates are scoped to visible connected installations and expire when paths change", () => {
  assert.deepEqual(availableUpdates([host, wsl], checks), [npm, linux]);
  assert.deepEqual(availableUpdates([wsl], checks), [linux]);
  assert.equal(toolLabel(linux), "npm · WSL Debian");
  for (const other of [
    { ...host, managed: false },
    { ...host, status: "conflict" },
    { ...host, installs: [{ ...host.installs[0], target: "other" }] },
  ]) {
    assert.deepEqual(availableUpdates([other], checks), []);
  }
});
test("update all proceeds sequentially, reports errors and continues", async () => {
  const calls = [],
    results = [];
  let busy = false;
  await updateSequentially(
    [npm, linux],
    async (item) => {
      assert.equal(busy, false);
      busy = true;
      calls.push(item);
      await Promise.resolve();
      busy = false;
      if (item === npm) throw Error("offline");
      return item.latest;
    },
    (outcome) => results.push(outcome),
  );
  assert.deepEqual(calls, [npm, linux]);
  assert.deepEqual(
    results.map((r) => r.ok),
    [false, true],
  );
  assert.match(results[0].message, /offline/);
  assert.match(results[1].message, /1\.1\.0/);
});

test("retry retains original positions and excludes completed or pending items", () => {
  const failed = { ok: false, message: "offline" };
  const results = [failed, { ok: true, message: "done" }, undefined, failed];
  assert.deepEqual(retryIndices(results), [0, 3]);
  assert.deepEqual(retryIndices(results, 3), [3]);
  for (const i of [1, 2, 4]) assert.deepEqual(retryIndices(results, i), []);
  results[0] = { ok: true, message: "done" };
  assert.deepEqual(retryIndices(results), [3]);
});
