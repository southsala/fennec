import test from "node:test";
import assert from "node:assert/strict";
import {
  preferencesKey,
  readPreferences,
  resolveLanguage,
} from "../src/features/settings/preferences.ts";

function read(data, legacy = null) {
  return readPreferences({
    getItem: (key) => (key === preferencesKey ? data : legacy),
  });
}

test("new settings retain automatic detection and migrate explicit themes", () => {
  assert.deepEqual(read(null), {
    language: "system",
    theme: "system",
    includeWSL: true,
    checkAppUpdates: true,
    collapsed: false,
  });
  assert.equal(read(null, "dark").theme, "dark");
  assert.equal(read('{"theme":"system"}', "light").theme, "system");
});

test("discard obsolete settings and retain supported preferences", () => {
  const saved = {
    language: "en",
    theme: "dark",
    includeWSL: false,
    checkAppUpdates: false,
    collapsed: true,
  };
  assert.deepEqual(
    read(
      JSON.stringify({
        ...saved,
        pinned: true,
        density: "regular",
        startPage: "managers",
        scanOnFocus: true,
      }),
    ),
    saved,
  );
});

test("invalid stored settings fall back without losing other valid preferences", () => {
  assert.deepEqual(read("{"), read(null));
  assert.deepEqual(
    read(
      '{"theme":false,"includeWSL":false,"pinned":"true","startPage":"other"}',
    ),
    { ...read(null), includeWSL: false },
  );
});

test("language follows the system until explicitly set and recovers from unsupported preferences", () => {
  const old = read('{"theme":"dark"}');
  assert.equal(resolveLanguage(old.language, "zh-Hans-CN"), "zh-CN");
  assert.equal(
    resolveLanguage(read('{"language":"system"}').language, "zh-Hant"),
    "zh-CN",
  );
  assert.equal(resolveLanguage(old.language, "fr-FR"), "en");
  assert.equal(
    resolveLanguage(read('{"language":"zh-CN"}').language, "en-US"),
    "zh-CN",
  );
  assert.equal(
    resolveLanguage(read('{"language":"en"}').language, "zh-CN"),
    "en",
  );
  assert.deepEqual(read('{"language":"toString","theme":"dark"}'), old);
});
