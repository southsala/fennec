import test from "node:test";
import assert from "node:assert/strict";
import {
  appCheckDelay,
  appUpdateKey,
  plainReleaseNotes,
  readAppUpdateHistory,
  showAppRelease,
} from "../src/features/settings/app-update.ts";

test("GitHub release notes remain plain text", () => {
  assert.equal(
    plainReleaseNotes("## Changes\n* **Linux** support\n- <img src=x>"),
    "Changes\n• Linux support\n• <img src=x>",
  );
});

test("automatic checks wait for startup and respect the last check across restarts", () => {
  const now = Date.UTC(2026, 0, 2);
  const hour = 60 * 60 * 1000;
  assert.equal(appCheckDelay(0, now), 5000);
  assert.equal(appCheckDelay(now, now), 24 * hour);
  assert.equal(appCheckDelay(now - hour, now), 23 * hour);
  assert.equal(appCheckDelay(now - 25 * hour, now), 5000);
  assert.equal(appCheckDelay(now + hour, now), 5000);
});

test("skipping suppresses only one version and manual checks always show their result", () => {
  const history = { checkedAt: Date.now(), skipped: "1.2.3" };
  const release = { version: "1.2.3", notes: "", available: true };
  const stored = readAppUpdateHistory({
    getItem: (key) => (key === appUpdateKey ? JSON.stringify(history) : null),
  });
  assert.deepEqual(stored, history);
  assert.equal(showAppRelease(release, stored, false), false);
  assert.equal(showAppRelease(release, stored, true), true);
  assert.equal(
    showAppRelease({ ...release, version: "1.2.4" }, stored, false),
    true,
  );
  assert.equal(
    showAppRelease({ ...release, available: false }, stored, false),
    false,
  );
  assert.equal(
    showAppRelease({ ...release, available: false }, stored, true),
    true,
  );
});

test("unavailable or corrupt storage never permanently suppresses updates", () => {
  for (const getItem of [
    () => "{",
    () => '{"checkedAt":"yesterday","skipped":false}',
    () => {
      throw new Error("unavailable");
    },
  ]) {
    assert.deepEqual(readAppUpdateHistory({ getItem }), {
      checkedAt: 0,
      skipped: "",
    });
  }
});
