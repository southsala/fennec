import { test } from "node:test";
import assert from "node:assert/strict";
import {
  licenseStatus,
  packageLicenseStatus,
} from "../src/features/packages/license.ts";
test("open source requires an unambiguous, fully recognized declaration", () => {
  for (const value of [
    "MIT",
    "Apache License 2.0",
    "GPL-2+",
    "LGPL-2.1-or-later",
    "BSD-3-Clause, MIT",
    "MIT OR Apache-2.0",
  ])
    assert.equal(licenseStatus(value)?.label, "开源", value);
  for (const value of [
    "",
    undefined,
    "Freeware",
    "BSD",
    "GPL",
    "MIT-like",
    "MIT AND Proprietary",
    "MIT WITH custom-exception",
    "https://github.com/example/tool",
    "SEE LICENSE IN LICENSE.md",
    "MIT, ",
  ])
    assert.equal(licenseStatus(value), undefined, value);
  assert.equal(licenseStatus("Proprietary")?.label, "专有");
});

test("freeware alone does not establish a proprietary license", () => {
  const terms = "https://www.google.com/intl/zh-CN/chrome/terms";
  assert.equal(
    packageLicenseStatus(
      "免费软件",
      "WinGet",
      "Google.Chrome.EXE",
      "Google LLC",
      terms,
    )?.label,
    "专有",
  );
  assert.equal(
    packageLicenseStatus(
      "免费软件",
      "WinGet",
      "Chromium.Chromium",
      "Google LLC",
      terms,
    ),
    undefined,
  );
  assert.equal(
    packageLicenseStatus(
      "Freeware",
      "WinGet",
      "Google.Chrome.EXE",
      "Google LLC",
      "https://example.com/terms",
    ),
    undefined,
  );
  assert.equal(
    packageLicenseStatus("Apache-2.0", "WinGet", "LocalSend.LocalSend")?.label,
    "开源",
  );
  assert.equal(
    packageLicenseStatus(
      "GPL-3.0-or-later",
      "WinGet",
      "BlenderFoundation.Blender",
    )?.label,
    "开源",
  );
});
test("Go runtime and a cached GPL text have the same open status in the table and details", () => {
  assert.equal(
    packageLicenseStatus("BSD-3-Clause", "mise", "go")?.label,
    "开源",
  );
  assert.equal(
    packageLicenseStatus("GPL-3.0", "Go Modules", "github.com/air-verse/air")
      ?.label,
    "开源",
  );
  assert.equal(
    packageLicenseStatus(undefined, "Go Modules", "github.com/air-verse/air"),
    undefined,
  );
});
