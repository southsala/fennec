import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";

const { managers, systems, runtimes, sources } = JSON.parse(
  readFileSync("src/assets/logos.json", "utf8"),
);
const catalog = readFileSync("internal/scan/catalog.go", "utf8");
const tools = Array.from(catalog.matchAll(/^\s*\{"([^"]+)",/gm), (m) => m[1]);
assert.deepEqual(
  Object.keys(managers).sort(),
  tools.sort(),
  "Every tool needs an image or a wordmark",
);
// The Pacman package and the Arch environment share one upstream image.
const files = new Set();
for (const [name, art] of Object.entries({
  ...managers,
  ...systems,
  ...runtimes,
})) {
  if (art?.wordmark) {
    assert.deepEqual(art, { wordmark: name });
    continue;
  }
  assert.ok(art?.file, name);
  files.add(art.file);
  if (art.dark) files.add(art.dark);
}
const used = [...files].sort();
assert.deepEqual(used, Object.keys(sources).sort());
assert.deepEqual(used, readdirSync("public/logos").sort());
const digest = (bytes) => createHash("sha256").update(bytes).digest("hex");
const queue = [...used];
async function verify() {
  while (queue.length) {
    const name = queue.pop();
    const { url, sha256 } = sources[name];
    assert.equal(new URL(url).protocol, "https:");
    const bytes = readFileSync("public/logos/" + name);
    assert.equal(digest(bytes), sha256, name);
    if (name.endsWith(".svg")) {
      assert.match(bytes.toString(), /<svg\b/);
      assert.doesNotMatch(
        bytes.toString(),
        /<(?:script|foreignObject|iframe)\b|\bhref\s*=\s*["'](?!#)|\bon\w+\s*=|@import|url\(\s*["']?https?:|<!ENTITY/i,
        name,
      );
    }
    if (process.argv.includes("--upstream")) {
      const response = await fetch(url, { signal: AbortSignal.timeout(20000) });
      assert.ok(response.ok, url);
      assert.equal(
        digest(Buffer.from(await response.arrayBuffer())),
        sha256,
        url,
      );
    }
  }
}
await Promise.all(Array.from({ length: 6 }, verify));
console.log(
  "Verified %d assets. Tool images: %d. Wordmarks: %d. Environments: %d.",
  used.length,
  Object.values(managers).filter((art) => art.file).length,
  Object.values(managers).filter((art) => art.wordmark).length,
  Object.keys(systems).length,
);
