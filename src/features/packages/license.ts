// SPDX License List, non-deprecated entries marked isOsiApproved (CC0).
// https://github.com/spdx/license-list-data/blob/main/json/licenses.json
import approved from "./osi-licenses.json" with { type: "json" };
const names = new Map<string, string>();
for (const [id, name] of Object.entries(approved)) {
  names.set(id.toLowerCase(), name);
  names.set(name.toLowerCase(), name);
}
const aliases: Record<string, string> = {
  expat: "MIT",
  "apache 2.0": "Apache-2.0",
  "apache license 2.0": "Apache-2.0",
  "apache license, version 2.0": "Apache-2.0",
  gplv2: "GPL-2.0-only",
  gplv3: "GPL-3.0-only",
  lgplv3: "LGPL-3.0-only",
  "bsd-3-clause license": "BSD-3-Clause",
  "bsd-2-clause license": "BSD-2-Clause",
};
// Match entire declarations. Ambiguous terms, exceptions and mixed grants stay unlabelled.
function match(value: string) {
  const key = value.toLowerCase();
  const id = key.replace(
    /^(a?gpl|lgpl)-(\d)(?:\.(\d))?(\+)?$/,
    (_, prefix, major, minor, plus) =>
      prefix +
      "-" +
      major +
      "." +
      (minor || "0") +
      (plus ? "-or-later" : "-only"),
  );
  return (
    names.get(key) ||
    names.get(id) ||
    (Object.hasOwn(aliases, key)
      ? names.get(aliases[key].toLowerCase())
      : undefined)
  );
}
export function licenseStatus(raw?: string) {
  const value = raw?.trim();
  if (!value) return;
  if (
    /^(proprietary(?: license| software)?|专有(?:软件|许可证)?)$/i.test(value)
  )
    return { label: "专有", reason: "软件包的许可证声明明确标为专有。" };
  if (/^GPL-[23]\.0$/.test(value))
    return {
      label: "开源",
      reason:
        "许可证文件为 GNU GPL 第 " +
        value[4] +
        " 版。是否允许后续版本取决于项目授权声明。",
    };
  const direct = match(value);
  const terms = direct
    ? [direct]
    : value.split(/\s+(?:AND|OR)\s+|,\s*/i).map((v) => match(v.trim()));
  if (terms.length && terms.every(Boolean))
    return {
      label: "开源",
      reason: terms.join("、") + "。声明的许可证均列入 SPDX 的 OSI 认可清单。",
    };
}

// Product-specific rules only apply to verified distribution identities.
export function packageLicenseStatus(
  value: string | undefined,
  manager: string,
  id: string,
  publisher?: string,
  terms?: string,
) {
  const status = licenseStatus(value);
  if (status) return status;
  if (
    manager === "WinGet" &&
    ["Google.Chrome.EXE", "Google.Chrome"].includes(id) &&
    publisher === "Google LLC" &&
    /^(免费软件|freeware)$/i.test(value?.trim() || "") &&
    terms &&
    /^https:\/\/www\.google\.com\/(?:intl\/[a-zA-Z-]+\/)?chrome\/terms\/?$/.test(
      terms,
    )
  ) {
    return {
      label: "专有",
      reason:
        "依据 Google Chrome 官方发行版及其许可条款。Chrome 含有开源的 Chromium 组件，免费仅说明收费方式。",
    };
  }
}
