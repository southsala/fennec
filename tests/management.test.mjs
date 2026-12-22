import test from "node:test";
import assert from "node:assert/strict";
import {
  inventory,
  installedIDs,
  packageScope,
  diagnosis,
  listScope,
  matchesSearch,
  readHidden,
  readManaged,
  readPackageOrder,
  savePackageOrder,
  selectMatches,
  setHidden,
  setManaged,
  sortPackages,
} from "../src/features/managers/management.ts";

test("安装入口只使用已接入且可搜索的来源，多环境不默认选择主机", () => {
  const host = {
    key: "host",
    name: "npm",
    managed: true,
    supportsSearch: true,
    supportsPackages: true,
    status: "ok",
    installs: [{ inPath: true }],
  };
  const debian = { ...host, key: "debian" };
  const other = { ...host, key: "other", name: "WinGet" };
  const unavailable = {
    ...host,
    name: "pip",
    key: "pip",
    supportsSearch: false,
  };
  const choices = (rows, name = "") => packageScope(rows, name, {}).install;
  assert.equal(choices([host, other], "npm").initialKey, "host");
  assert.equal(choices([host, other]).initialKey, "");
  assert.equal(choices([host, debian, other], "npm").initialKey, "");
  assert.deepEqual(choices([host, debian, other], "npm").sources, [
    host,
    debian,
  ]);
  assert.deepEqual(choices([host, unavailable], "pip").sources, []);
  assert.equal(choices([host, unavailable], "pip").available, false);
  assert.deepEqual(
    choices([
      host,
      unavailable,
      { ...other, status: "conflict" },
      { ...debian, managed: false },
    ]),
    { initialKey: "host", sources: [host], available: true },
  );
  assert.equal(choices([unavailable]).available, false);
  assert.ok(
    installedIDs({ name: "APT" }, { items: [{ id: "curl:amd64" }] }).has(
      "curl",
    ),
  );
  assert.ok(
    installedIDs(other, { items: [{ id: "Mozilla.Firefox" }] }).has(
      "mozilla.firefox",
    ),
  );
});

function preferences(initial = null) {
  const data = new Map();
  return {
    getItem: (key) => data.get(key) ?? initial,
    setItem: (key, value) => data.set(key, value),
  };
}

const results = [
  {
    env: { id: "host", name: "Windows", wsl: false },
    managers: [
      {
        name: "npm",
        status: "conflict",
        issues: ["duplicate"],
        installs: [
          { path: "a", target: "a", version: "12.1" },
          { path: "b", target: "b", version: "10.2" },
        ],
        category: "JavaScript",
      },
      {
        name: "pip",
        category: "Python",
        status: "error",
        issues: ["missing version"],
        installs: [],
      },
    ],
  },
  {
    env: { id: "wsl:Debian", name: "Debian", wsl: true },
    managers: [
      {
        name: "npm",
        category: "JavaScript",
        status: "ok",
        issues: [],
        installs: [],
      },
    ],
  },
];

test("package ordering keeps the default intact and breaks ties by environment or name", () => {
  const [host, pip, debian] = inventory(results, new Set()).all;
  const rows = [debian, pip, host];
  assert.deepEqual(sortPackages(rows, "name"), [host, debian, pip]);
  assert.deepEqual(sortPackages(rows, "env"), [host, pip, debian]);
  assert.deepEqual(sortPackages(rows, "default"), [debian, pip, host]);
});

test("manual order survives rescans and never changes connected tools or hidden slots", () => {
  const storage = preferences();
  const { all } = inventory(results, new Set());
  const [host, pip, debian] = all;
  const selected = setManaged(storage, new Set(), pip.key, true);
  savePackageOrder(storage, [], all, [debian.key, host.key]);
  assert.deepEqual(readManaged(storage), selected);
  const order = readPackageOrder(storage);
  assert.deepEqual(order, [debian.key, pip.key, host.key]);
  const refreshed = inventory(results.toReversed(), selected).all;
  const keys = (rows) => rows.map((row) => row.key);
  assert.deepEqual(keys(sortPackages(refreshed, "default", order)), order);
  assert.deepEqual(keys(sortPackages(refreshed, "name", order)), [
    host.key,
    debian.key,
    pip.key,
  ]);
  assert.deepEqual(readPackageOrder(storage), order);
  savePackageOrder(storage, order, all, []);
  assert.deepEqual(readPackageOrder(storage), []);
  assert.deepEqual(readManaged(storage), selected);
});

test("an offline tool keeps its position and new discoveries are appended", () => {
  const storage = preferences();
  const { all } = inventory(results, new Set());
  const [host, pip, debian] = all;
  const saved = savePackageOrder(
    storage,
    [host.key, debian.key, pip.key],
    [host, pip],
    [pip.key, host.key],
  );
  assert.deepEqual(saved, [pip.key, debian.key, host.key]);
  const added = { ...host, key: "new" };
  assert.deepEqual(sortPackages([added, ...all], "default", saved), [
    pip,
    debian,
    host,
    added,
  ]);
  assert.deepEqual(readPackageOrder(preferences("invalid")), []);
});

test("discovery and broken preferences never opt a tool in", () => {
  for (const raw of [null, "invalid", "{}", "[42]"]) {
    const view = inventory(results, readManaged(preferences(raw)));
    assert.equal(view.all.length, 3);
    assert.ok(
      view.all.every((row) => row.status === "unmanaged" && !row.issues.length),
    );
    assert.equal(view.managed.length, 0);
    assert.equal(view.problems.length, 0);
  }
});

test("choices survive refresh and apply per environment to the latest scan", () => {
  const storage = preferences();
  const {
    all: [host, pip, wsl],
  } = inventory(results, readManaged(storage));
  setManaged(storage, new Set(), host.key, true);
  const selected = readManaged(storage);
  const view = inventory(results.toReversed(), selected);
  assert.deepEqual(
    view.problems.map((row) => row.key),
    [host.key],
  );
  assert.deepEqual(view.managed[0].installs, results[0].managers[0].installs);
  assert.ok(!view.all.some((row) => row.status === "error"));
  assert.equal(view.managed.length, 1);
  const both = setManaged(storage, selected, wsl.key, true);
  setManaged(storage, both, host.key, false);
  const next = inventory(results, readManaged(storage));
  assert.deepEqual(
    next.managed.map((row) => row.key),
    [wsl.key],
  );
  assert.equal(next.problems.length, 0);
  assert.deepEqual(
    next.all.filter((row) => !row.managed).map((row) => row.key),
    [host.key, pip.key],
  );
  assert.equal(next.managed[0].status, "ok");
  assert.deepEqual(inventory([results[0]], both).managed, view.managed);
});

test("only added tools enter the managed group, without hiding discoveries from the picker", () => {
  const empty = listScope(results, new Set(), "");
  assert.equal(empty.candidates.length, 3);
  assert.deepEqual(empty.listed, []);
  const [host, , debian] = empty.candidates;
  const selected = new Set([host.key]);
  const main = listScope(results, selected, "");
  assert.deepEqual(
    main.listed.map((row) => row.key),
    [host.key],
  );
  assert.equal(main.candidates.length, 3);
  assert.equal(main.problems.length, 1);
  const wsl = listScope(results, selected, "wsl:Debian");
  assert.deepEqual(
    wsl.candidates.map((row) => row.key),
    [debian.key],
  );
  assert.equal(wsl.managedCount, 0);
  assert.deepEqual(wsl.problems, []);
  selected.add(debian.key);
  assert.equal(listScope(results, selected, "").managedCount, 2);
  assert.equal(listScope(results, selected, "").problems.length, 1);
  selected.delete(host.key);
  assert.equal(listScope(results, selected, "host").managedCount, 0);
  assert.equal(listScope(results, selected, "host").candidates.length, 2);
  assert.ok(matchesSearch(host, " NPM "));
  assert.ok(matchesSearch(host, "10.2"));
  assert.ok(matchesSearch(host, "Windows"));
  assert.ok(!matchesSearch(host, "Debian"));
});

test("setup guidance follows detected tools and the last switch in each environment", () => {
  const selected = new Set();
  const [host, , debian] = inventory(results, selected).all;
  const view = (env = "") => listScope(results, selected, env);
  assert.equal(listScope([], selected, "").needsSetup, false);
  assert.equal(view("missing").needsSetup, false);
  assert.equal(view().needsSetup, true);
  selected.add(host.key);
  assert.equal(view().needsSetup, false);
  assert.equal(view("wsl:Debian").needsSetup, true);
  selected.add(debian.key);
  assert.equal(view("wsl:Debian").needsSetup, false);
  selected.delete(host.key);
  assert.equal(view("host").needsSetup, true);
  assert.equal(view().needsSetup, false);
  selected.delete(debian.key);
  assert.equal(view().needsSetup, true);
});

test("search includes unconfigured tools while diagnostics only include connected tools", () => {
  const [host, , debian] = inventory(results, new Set()).all;
  const selected = new Set([host.key]);
  const view = (query) =>
    listScope(results, selected, "", new Set([host.key]), query);
  assert.deepEqual(
    view("npm").hiddenPackages.map((row) => row.key),
    [host.key],
  );
  assert.deepEqual(
    view("javascript").packages.map((row) => row.key),
    [debian.key],
  );
  assert.deepEqual(
    view("npm").problems.map((row) => row.key),
    [host.key],
  );
  assert.deepEqual(view("Debian").problems, []);
  assert.deepEqual(view("pip").problems, []);
  assert.equal(view("missing").candidates.length, 3);
});

test("inline actions distinguish conflicts, missing PATH, probe failures and healthy tools", () => {
  const [host, pip, wsl] = inventory(results, new Set()).all;
  const [npm, failed, healthy] = inventory(
    results,
    new Set([host.key, pip.key, wsl.key]),
  ).all;
  assert.equal(diagnosis(host), null);
  assert.equal(diagnosis(healthy), null);
  assert.equal(diagnosis(npm).action, "查看冲突");
  assert.match(diagnosis(npm).reason, /2 个安装位置/);
  const outside = { ...failed, installs: [{ inPath: false, problem: "" }] };
  assert.equal(diagnosis(outside).action, "如何修复");
  assert.match(diagnosis(outside).advice, /Windows/);
  assert.match(diagnosis({ ...outside, env: wsl.env }).advice, /Debian/);
  const timeout = {
    ...failed,
    installs: [{ inPath: true, problem: "检测超时或已取消" }],
  };
  assert.equal(diagnosis(timeout).action, "重新检测");
  assert.match(diagnosis(timeout).reason, /超时/);
  assert.equal(
    diagnosis({ ...failed, installs: [{ inPath: true, problem: "version" }] })
      .reason,
    "无法获取版本",
  );
});

test("a failed write leaves the active selection intact", () => {
  const current = new Set(["existing"]);
  const full = {
    setItem: () => {
      throw new Error("storage full");
    },
  };
  assert.throws(() => setManaged(full, current, "new", true), /storage full/);
  assert.deepEqual([...current], ["existing"]);
});

test("batch selection applies to matches and distinguishes copies in different environments", () => {
  const [host, pip, wsl] = inventory(results, new Set()).all;
  const rows = inventory(results, new Set([host.key])).all;
  const matches = rows.filter((row) => matchesSearch(row, "npm"));
  const first = new Set([host.key, pip.key]);
  assert.deepEqual(
    selectMatches(first, matches, "all"),
    new Set([host.key, pip.key, wsl.key]),
  );
  assert.deepEqual(
    selectMatches(first, matches, "invert"),
    new Set([pip.key, wsl.key]),
  );
  assert.deepEqual(
    selectMatches(first, matches, "unmanaged"),
    new Set([wsl.key]),
  );
  assert.deepEqual(first, new Set([host.key, pip.key]));
});

test("the hidden group follows environment and search, and showing a single copy preserves its settings", () => {
  const storage = preferences();
  const [host, pip, wsl] = inventory(results, new Set()).all;
  const selected = setManaged(storage, new Set(), host.key, true);
  const keys = [wsl.key, pip.key, host.key];
  const order = savePackageOrder(storage, [], [host, pip, wsl], keys);
  setHidden(storage, new Set(), keys, true);
  const view = (env = "") =>
    listScope(results, selected, env, readHidden(storage));
  const matches = () =>
    sortPackages(view().hiddenPackages, "default", order)
      .filter((row) => matchesSearch(row, "npm"))
      .map((row) => row.key);
  assert.deepEqual(matches(), [wsl.key, host.key]);
  assert.equal(view("host").hiddenPackages.length, 2);
  assert.equal(view().packages.length, 0);
  setHidden(storage, readHidden(storage), [host.key], false);
  assert.deepEqual(matches(), [wsl.key]);
  assert.equal(view().packages[0].managed, true);
  assert.equal(view().packages[0].status, "conflict");
  assert.deepEqual(readPackageOrder(storage), keys);
  setHidden(storage, readHidden(storage), [pip.key], false);
  assert.equal(view("host").hiddenPackages.length, 0);
  assert.equal(
    view("host").packages.find((row) => row.key === pip.key).managed,
    false,
  );
  assert.deepEqual(readManaged(storage), selected);
});

test("hiding affects only package visibility, survives rescans and can be fully reversed", () => {
  const storage = preferences();
  const [host, pip, wsl] = inventory(results, new Set()).all;
  const selected = setManaged(storage, new Set(), host.key, true);
  setHidden(storage, new Set(), [host.key, pip.key], true);
  const hidden = readHidden(storage);
  const view = listScope(results.toReversed(), selected, "", hidden);
  assert.deepEqual(
    view.packages.map((row) => row.key),
    [wsl.key],
  );
  assert.equal(view.needsSetup, false);
  const empty = listScope(results, selected, "host", hidden);
  assert.equal(empty.packages.length, 0);
  assert.equal(empty.candidates.length, 2);
  assert.deepEqual(
    view.problems.map((row) => row.key),
    [host.key],
  );
  const restored = setHidden(storage, hidden, [pip.key, host.key], false);
  assert.deepEqual(readManaged(storage), selected);
  assert.equal(readHidden(storage).size, 0);
  assert.equal(listScope(results, selected, "", restored).packages.length, 3);
  assert.throws(() =>
    setHidden(
      {
        setItem() {
          throw new Error("full");
        },
      },
      hidden,
      [host.key],
      false,
    ),
  );
  assert.equal(hidden.size, 2);
});

test("the sidebar excludes disconnected managers and their cached packages per environment", () => {
  const selected = new Set();
  const [host, pip, debian] = inventory(results, selected).all;
  const data = {
    [host.key]: { items: [1, 2] },
    [pip.key]: { items: [3] },
    [debian.key]: { items: [4] },
  };
  const scope = (name = "") =>
    packageScope(inventory(results, selected).all, name, data);
  selected.add(debian.key);
  assert.deepEqual(
    scope().managers.map((m) => [m.name, m.count]),
    [["npm", 1]],
  );
  assert.equal(scope().total, 1);
  assert.deepEqual(
    scope().active.map((row) => row.key),
    [debian.key],
  );
  assert.deepEqual(
    scope("npm").sources.map((row) => row.key),
    [debian.key],
  );
  assert.deepEqual(scope("pip").sources, []);
  selected.delete(debian.key);
  assert.deepEqual(scope().managers, []);
  assert.deepEqual(scope().sources, []);
  assert.equal(scope().total, 0);
});

function connectedRows(scan) {
  const keys = inventory(scan, new Set()).all.map((row) => row.key);
  return inventory(scan, new Set(keys)).managed;
}

test("connecting several environments saves one selection without losing previous choices", () => {
  const [host, pip, debian] = connectedRows(results);
  const current = new Set([pip.key]);
  const storage = preferences();
  const next = setManaged(storage, current, [host.key, debian.key], true);
  assert.deepEqual(next, new Set([pip.key, host.key, debian.key]));
  assert.deepEqual(readManaged(storage), next);
  assert.deepEqual(current, new Set([pip.key]));
});

test("badges count actionable updates across connected sources only", () => {
  const [host, pip, debian] = connectedRows(results);
  const data = {
    [host.key]: { items: [{ update: "upgrade" }, { latest: "3" }] },
    [pip.key]: { items: [{ update: "upgrade" }, { update: "upgrade" }] },
    [debian.key]: { items: [{ update: "" }, { update: "upgrade" }] },
  };
  const rows = [host, { ...pip, managed: false }, debian];
  assert.equal(packageScope(rows, "", data).updateCount, 2);
  assert.deepEqual(
    packageScope([host, pip, debian], "npm", data).managers.map((m) => [
      m.name,
      m.updateCount,
    ]),
    [
      ["npm", 2],
      ["pip", 2],
    ],
  );
  assert.equal(packageScope(rows, "npm", data).updateCount, 2);
  assert.equal(packageScope([host], "", data).updateCount, 1);
});

test("one manager group spans environments but actions keep separate sources", () => {
  const [host, pip, debian] = connectedRows(results);
  const data = {
    [host.key]: { items: [1, 2] },
    [debian.key]: { items: [3] },
    [pip.key]: { items: [] },
  };
  const scope = packageScope([host, pip, debian], "npm", data);
  assert.deepEqual(
    scope.managers.map((m) => [m.name, m.count]),
    [
      ["npm", 3],
      ["pip", 0],
    ],
  );
  assert.deepEqual(scope.sources, [host, debian]);
  assert.deepEqual(scope.active, [host, debian]);
  assert.deepEqual(packageScope([debian], "npm", data).active, [debian]);
  assert.equal(
    packageScope([host, debian], "npm", {}).managers[0].pending,
    true,
  );
});

test("DNF and RPM count shared packages once and keep RPM selectable", () => {
  const high = "DNF";
  const low = "RPM";
  const rows = connectedRows([
    { env: { id: "a" }, managers: [{ name: high }, { name: low }] },
    { env: { id: "b" }, managers: [{ name: low }] },
  ]);
  const data = Object.fromEntries(
    rows.map((row) => [row.key, { items: [{ update: "upgrade" }, {}] }]),
  );
  const scope = packageScope(rows, "", data);
  assert.deepEqual(scope.active, [rows[0], rows[2]]);
  assert.equal(scope.total, 4);
  assert.equal(scope.updateCount, 2);
  assert.deepEqual(scope.sources, rows);
  assert.deepEqual(packageScope(rows, low, data).active, rows.slice(1));
  data[rows[0].key].items = [];
  assert.equal(packageScope(rows, "", data).total, 4);
  assert.equal(packageScope(rows, "", data).updateCount, 2);
});

test("APT replaces DPKG only in its own distribution and can be disconnected", () => {
  const results = [
    { env: { id: "wsl:one" }, managers: [{ name: "DPKG" }, { name: "APT" }] },
    { env: { id: "wsl:two" }, managers: [{ name: "DPKG" }] },
  ];
  const old = new Set(
    results.map(({ env }) => JSON.stringify([env.id, "DPKG"])),
  );
  const { all, managed } = inventory(results, old);
  assert.deepEqual(
    all.map((row) => row.name),
    ["APT", "DPKG"],
  );
  assert.equal(managed.length, 2);
  const lists = Object.fromEntries(
    managed.map((row) => [row.key, { items: [{ update: "upgrade" }] }]),
  );
  const scope = packageScope(all, "", lists);
  assert.equal(scope.total, 2);
  assert.equal(scope.updateCount, 2);
  assert.deepEqual(packageScope(all, "DPKG", lists).active, [managed[1]]);
  const next = setManaged({ setItem() {} }, old, managed[0].key, false);
  assert.deepEqual(
    inventory(results, next).managed.map((row) => row.env.id),
    ["wsl:two"],
  );
});
