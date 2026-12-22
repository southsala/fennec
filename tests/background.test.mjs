import test from "node:test";
import assert from "node:assert/strict";
import { setImmediate as settle } from "node:timers/promises";
import {
  hostSources,
  hostUpdates,
  startBackgroundChecks,
} from "../src/lib/background.ts";

test("tray checks ignore WSL, disconnected sources and malformed keys", () => {
  const names = hostSources(
    new Set([
      '["host","pip"]',
      '["wsl:Debian","npm"]',
      "bad",
      '["host",false]',
      '["host","npm"]',
    ]),
  );
  assert.deepEqual(names, ["pip", "npm"]);
  const item = {
    id: "foo",
    version: "1",
    latest: "2",
    location: "",
    update: "update",
  };
  const last = { items: [item, { ...item, update: "" }] };
  const data = {
    '["host","pip"]': last,
    '["host","npm"]': last,
    '["host","Bun"]': last,
  };
  const checks = new Map();
  assert.equal(hostUpdates(names, data, checks).length, 2);
  checks.set("pip", []);
  const remaining = hostUpdates(names, data, checks);
  assert.equal(remaining.length, 1);
  checks.set("npm", [{ ...item, latest: "3" }]);
  assert.notDeepEqual(hostUpdates(names, data, checks), remaining);
  assert.deepEqual(
    hostUpdates(names.toReversed(), data, checks),
    hostUpdates(names, data, checks),
  );
  assert.equal(last.items.length, 2);
});

function clock(t) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  return async (hours) => {
    t.mock.timers.tick(hours * 3600000);
    await settle();
  };
}

test("checks wait for an inactive interval and refresh once when returning", async (t) => {
  const tick = clock(t);
  let activate,
    checks = 0,
    refreshes = 0;
  const stop = startBackgroundChecks(
    6,
    (fn) => {
      activate = fn;
      fn(true);
      return () => {
        activate = undefined;
      };
    },
    async () => {
      checks++;
    },
    () => {
      refreshes++;
    },
  );
  await tick(24);
  activate(false);
  await tick(5);
  activate(true);
  assert.equal(checks, 0);
  assert.equal(refreshes, 0);
  activate(false);
  await tick(5);
  activate(false);
  await tick(1);
  assert.equal(checks, 1);
  await tick(6);
  assert.equal(checks, 2);
  activate(true);
  activate(true);
  assert.equal(refreshes, 1);
  activate(false);
  stop();
  await tick(24);
  assert.equal(activate, undefined);
  assert.equal(checks, 2);
});

test("hidden launch schedules one check and foreground cancels in-flight reads", async (t) => {
  const tick = clock(t);
  const gate = Promise.withResolvers();
  let activate,
    refreshes = 0;
  const requests = [];
  const stop = startBackgroundChecks(
    1,
    (fn) => {
      activate = fn;
      fn(false);
      return () => {};
    },
    async (signal) => {
      requests.push(signal);
      await gate.promise;
    },
    () => {
      refreshes++;
    },
  );
  await tick(1);
  await tick(24);
  assert.equal(requests.length, 1);
  activate(true);
  assert.ok(requests[0].aborted);
  gate.resolve();
  await settle();
  await tick(24);
  assert.equal(requests.length, 1);
  assert.equal(refreshes, 0);
  stop();
});
