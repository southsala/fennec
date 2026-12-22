import test from "node:test";
import assert from "node:assert/strict";
import { setImmediate as settle } from "node:timers/promises";
import { startAutoScan } from "../src/lib/auto-scan.ts";

const host = { id: "host", name: "Windows", wsl: false };
const wsl = { id: "wsl:Debian", name: "Debian", wsl: true };
const result = (env) => ({ env, managers: [], error: "" });

function run(overrides = {}, active = true) {
  const published = [];
  const errors = [];
  let notify;
  const { stop, refresh } = startAutoScan(
    {
      list: async () => ({ envs: [host], warning: "" }),
      inspect: async () => result(host),
      ...overrides,
    },
    (listener) => {
      notify = listener;
      listener(active);
      return () => {
        notify = undefined;
      };
    },
    (snapshot) => published.push(snapshot),
    (message) => errors.push(message),
  );
  return {
    published,
    errors,
    stop,
    refresh,
    activate: (active) => notify?.(active),
  };
}

const minute = 60_000;
function clock(t) {
  t.mock.timers.enable({ apis: ["Date", "setTimeout"] });
  return async (minutes) => {
    t.mock.timers.tick(minutes * minute);
    await settle();
  };
}

test("only time in the foreground counts, including across repeated returns", async (t) => {
  const tick = clock(t);
  const { activate, published, stop } = run();
  await settle();
  assert.equal(published.length, 1);
  for (let i = 0; i < 3; i++) {
    await tick(1);
    activate(false);
    await tick(90);
    activate(true);
    activate(true);
    await settle();
    assert.equal(published.length, 1);
  }
  await tick(2);
  assert.equal(published.length, 2);
  await tick(5);
  assert.equal(published.length, 3);
  stop();
  await tick(60);
  assert.equal(published.length, 3);
});

test("background launch waits for activation and manual scans restart the interval", async (t) => {
  const tick = clock(t);
  const { activate, published, refresh, stop } = run({}, false);
  await tick(90);
  assert.equal(published.length, 0);
  activate(true);
  await settle();
  assert.equal(published.length, 1);
  await tick(4);
  await refresh();
  await tick(1);
  assert.equal(published.length, 2);
  await tick(4);
  assert.equal(published.length, 3);
  stop();
});

test("slow WSL scan keeps the previous snapshot and never queues overlapping scans", async (t) => {
  const tick = clock(t);
  const gate = Promise.withResolvers();
  let scans = 0;
  const { activate, published, stop } = run({
    list: async () => ({
      envs: ++scans === 1 ? [host] : [wsl, host],
      warning: "",
    }),
    inspect: async (id) => (id === host.id ? result(host) : gate.promise),
  });
  await settle();
  await tick(5);
  for (let i = 0; i < 4; i++) {
    await tick(5);
    activate(false);
    activate(true);
    await settle();
  }
  assert.equal(scans, 2);
  assert.equal(published.length, 1);
  assert.deepEqual(published[0].results, [result(host)]);
  gate.resolve(result(wsl));
  await settle();
  assert.equal(scans, 2);
  assert.equal(published.length, 2);
  assert.deepEqual(published[1].results, [result(host), result(wsl)]);
  stop();
});

test("a failed inventory can retry on schedule and a failed environment is isolated", async (t) => {
  const tick = clock(t);
  let first = true;
  const { activate, errors, published, stop } = run({
    list: async () => {
      if (first) {
        first = false;
        throw Error("offline");
      }
      return { envs: [host, wsl], warning: "" };
    },
    inspect: async (id) => {
      if (id === wsl.id) throw Error("unavailable");
      return result(host);
    },
  });
  await settle();
  assert.match(errors[0], /offline/);
  assert.equal(published.length, 0);
  activate(false);
  activate(true);
  await settle();
  await tick(5);
  assert.deepEqual(published[0].results[0], result(host));
  assert.match(published[0].results[1].error, /unavailable/);
  stop();
});

test("manual diagnosis retries the scan and shares in-flight work", async () => {
  let calls = 0;
  const { refresh, stop, published } = run({
    inspect: async () => ({
      ...result(host),
      error: ++calls === 1 ? "timeout" : "",
    }),
  });
  await settle();
  assert.equal(published[0].results[0].error, "timeout");
  const retry = refresh();
  assert.equal(refresh(), retry);
  const snapshot = await retry;
  assert.equal(calls, 2);
  assert.equal(snapshot, published[1]);
  assert.equal(snapshot.results[0].error, "");
  stop();
  assert.equal(await refresh(), undefined);
  assert.equal(calls, 2);
});

test("dispose discards in-flight results and queued rescans", async () => {
  let calls = 0;
  const { activate, published, stop } = run({
    inspect: async () => {
      calls++;
      return result(host);
    },
  });
  activate(false);
  activate(true);
  stop();
  await settle();
  assert.equal(calls, 1);
  assert.deepEqual(published, []);
});

test("a warm launch reuses the remaining interval, then publishes a live scan", async (t) => {
  const tick = clock(t);
  await tick(10);
  let calls = 0;
  const cached = {
    stamp: Date.now() - 3 * minute,
    envs: [host],
    results: [result(host)],
  };
  const app = run({
    restore: async () => cached,
    list: async () => {
      calls++;
      return { envs: [host], warning: "" };
    },
  });
  await tick(0);
  assert.equal(app.published[0].cached, cached);
  await tick(1);
  assert.equal(calls, 0);
  await tick(1);
  assert.equal(calls, 1);
  assert.equal(app.published[1].cached, undefined);
  app.stop();
});

test("stale data is visible before refresh and a late restore cannot replace a manual scan", async (t) => {
  const tick = clock(t);
  await tick(10);
  const cached = { stamp: 1, envs: [host], results: [result(host)] };
  const app = run({ restore: async () => cached });
  await tick(0);
  assert.deepEqual(
    app.published.map((s) => !!s.cached),
    [true, false],
  );
  app.stop();
  const gate = Promise.withResolvers();
  const manual = run({ restore: () => gate.promise });
  await manual.refresh();
  gate.resolve(cached);
  await tick(0);
  assert.deepEqual(
    manual.published.map((s) => !!s.cached),
    [false],
  );
  manual.stop();
  const broken = run({
    restore: async () => {
      throw Error("unreadable");
    },
  });
  await tick(0);
  assert.equal(broken.published.length, 1);
  broken.stop();
});
