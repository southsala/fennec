import type { Environment, Manager, PackageList, Result } from "@/mygo";

export type Row = Manager & { env: Environment; key: string; managed: boolean };
export type PackageOrder = "default" | "name" | "env";

const alphabet = new Intl.Collator("zh-CN", {
  numeric: true,
  sensitivity: "base",
});

export function sortPackages(
  rows: Row[],
  order: PackageOrder,
  saved: string[] = [],
) {
  if (order === "default") {
    if (!saved.length) return rows;
    const positions = new Map(saved.map((key, index) => [key, index]));
    return [...rows].sort(
      (a, b) =>
        (positions.get(a.key) ?? saved.length) -
        (positions.get(b.key) ?? saved.length),
    );
  }
  return [...rows].sort((a, b) => {
    const byName = alphabet.compare(a.name, b.name);
    const byEnv =
      Number(a.env.wsl) - Number(b.env.wsl) ||
      alphabet.compare(a.env.name, b.env.name);
    return order === "env" ? byEnv || byName : byName || byEnv;
  });
}

const preference = "fennec.managed.v1";
const hiddenPreference = "fennec.hidden.v1";
const orderPreference = "fennec.package-order.v1";

function readKeys(
  storage: Pick<Storage, "getItem">,
  name: string,
): Set<string> {
  try {
    const values: unknown = JSON.parse(storage.getItem(name) ?? "[]");
    if (Array.isArray(values) && values.every((key) => typeof key === "string"))
      return new Set(values);
  } catch {
    // A missing or unreadable preference must never opt tools in.
  }
  return new Set();
}

export function readManaged(storage: Pick<Storage, "getItem">) {
  return readKeys(storage, preference);
}

export function readHidden(storage: Pick<Storage, "getItem">) {
  return readKeys(storage, hiddenPreference);
}

export function setHidden(
  storage: Pick<Storage, "setItem">,
  current: ReadonlySet<string>,
  keys: string[],
  hide: boolean,
) {
  const next = new Set(current);
  for (const key of keys) {
    if (hide) next.add(key);
    else next.delete(key);
  }
  storage.setItem(hiddenPreference, JSON.stringify([...next]));
  return next;
}

export function selectMatches(
  current: ReadonlySet<string>,
  matches: Row[],
  action: "all" | "invert" | "unmanaged",
) {
  const next = action === "unmanaged" ? new Set<string>() : new Set(current);
  for (const row of matches) {
    if (action === "unmanaged" && row.managed) continue;
    if (action === "invert" && current.has(row.key)) next.delete(row.key);
    else next.add(row.key);
  }
  return next;
}

export function readPackageOrder(storage: Pick<Storage, "getItem">) {
  return [...readKeys(storage, orderPreference)];
}

export function savePackageOrder(
  storage: Pick<Storage, "setItem">,
  previous: string[],
  all: Row[],
  reordered: string[],
) {
  // Replace only visible slots, keeping other groups, search misses and offline environments in place.
  const keys = new Set([...previous, ...all.map((row) => row.key)]);
  const moved = new Set(reordered);
  let index = 0;
  const next = reordered.length
    ? [...keys].map((key) => (moved.has(key) ? reordered[index++] : key))
    : [];
  storage.setItem(orderPreference, JSON.stringify(next));
  return next;
}

export function setManaged(
  storage: Pick<Storage, "setItem">,
  current: ReadonlySet<string>,
  keys: string | string[],
  enabled: boolean,
) {
  const next = new Set(current);
  for (const key of typeof keys === "string" ? [keys] : keys) {
    // Retire the old preference on an explicit APT toggle, including disconnect.
    if (key.endsWith(',"APT"]'))
      next.delete(key.replace(/"APT"\]$/, '"DPKG"]'));
    if (enabled) next.add(key);
    else next.delete(key);
  }
  storage.setItem(preference, JSON.stringify([...next]));
  return next;
}

// One choice covers all installations of a tool in one environment.
export function inventory(results: Result[], selected: ReadonlySet<string>) {
  const all: Row[] = [];
  for (const result of results) {
    const hasAPT = result.managers.some((m) => m.name === "APT");
    for (const manager of result.managers) {
      if (hasAPT && manager.name === "DPKG") continue;
      const key = JSON.stringify([result.env.id, manager.name]);
      const managed =
        selected.has(key) ||
        (manager.name === "APT" &&
          selected.has(JSON.stringify([result.env.id, "DPKG"])));
      all.push({
        ...manager,
        key,
        env: result.env,
        managed,
        status: managed ? manager.status : "unmanaged",
        issues: managed ? manager.issues : [],
      });
    }
  }
  const managed = all.filter((row) => row.managed);
  const problems = managed.filter((row) => row.status !== "ok");
  return { all, managed, problems };
}

export function listScope(
  results: Result[],
  selected: ReadonlySet<string>,
  env: string,
  hidden: ReadonlySet<string> = new Set(),
  query = "",
  categoryLabel?: (value: string) => string,
) {
  const { all, managed, problems } = inventory(results, selected);
  const inScope = (row: Row) => !env || row.env.id === env;
  const candidates = all.filter(inScope);
  const matches = candidates.filter((row) =>
    matchesSearch(row, query, categoryLabel),
  );
  const managedCount = managed.filter(inScope).length;
  return {
    all,
    listed: managed,
    managedCount,
    needsSetup: candidates.length > 0 && managedCount === 0,
    problems: problems.filter(
      (row) => inScope(row) && matchesSearch(row, query, categoryLabel),
    ),
    candidates,
    packages: matches.filter((row) => !hidden.has(row.key)),
    hiddenPackages: matches.filter((row) => hidden.has(row.key)),
  };
}

export function canSearch(row: Row) {
  return (
    row.managed &&
    row.supportsPackages &&
    row.supportsSearch &&
    row.status === "ok" &&
    row.installs.length === 1 &&
    row.installs[0].inPath
  );
}
export function installOptions(rows: Row[], manager: string) {
  const sources = rows.filter(
    (row) => (!manager || row.name === manager) && canSearch(row),
  );
  return {
    sources,
    available: sources.length > 0,
    initialKey: sources.length === 1 ? sources[0].key : "",
  };
}

export function installedIDs(source: Row, list?: PackageList) {
  const ids = new Set<string>();
  for (const item of list?.items ?? []) {
    const id = item.id.toLowerCase();
    ids.add(id);
    if (source.name === "APT") ids.add(id.split(":")[0]);
    if (source.name === "DNF") ids.add(id.replace(/\.[^.]+$/, ""));
  }
  return ids;
}

export function packageScope(
  candidates: Row[],
  manager: string,
  data: Record<string, PackageList>,
) {
  // Connections are per environment, so filter before grouping by name.
  const rows = candidates.filter((row) => row.managed);
  const groups = new Map<string, Row[]>();
  for (const row of rows) {
    const group = groups.get(row.name);
    if (group) group.push(row);
    else groups.set(row.name, [row]);
  }
  // RPM remains selectable separately from DNF within the same environment.
  const aggregate = rows.filter(
    (row) =>
      row.name !== "RPM" ||
      !groups
        .get("DNF")
        ?.some(
          (other) =>
            other.env.id === row.env.id && data[other.key]?.items.length,
        ),
  );
  const count = (group: Row[]) =>
    group.reduce((sum, row) => sum + (data[row.key]?.items.length ?? 0), 0);
  const countUpdates = (group: Row[]) =>
    group.reduce(
      (sum, row) =>
        sum + (data[row.key]?.items.filter((item) => item.update).length ?? 0),
      0,
    );
  const sources = manager ? (groups.get(manager) ?? []) : rows;
  return {
    sources,
    active: manager ? sources : aggregate,
    install: installOptions(rows, manager),
    total: count(aggregate),
    updateCount: countUpdates(aggregate),
    managers: Array.from(groups, ([name, group]) => ({
      name,
      count: count(group),
      environments: group.map((row) => row.env),
      updateCount: countUpdates(group),
      pending: group.some((row) => !data[row.key]),
      failed: group.every((row) => data[row.key]?.failed),
    })),
  };
}

export function diagnosis(row: Row) {
  if (!row.managed || row.status === "ok") return null;
  if (row.status === "conflict") {
    return {
      reason: `发现 ${row.installs.length} 个安装位置`,
      action: "查看冲突",
      retry: false,
      advice:
        "对照下方路径和版本，确认 PATH 首选项是否符合预期。若需要切换版本，请在版本管理器中切换，或调整 PATH 中目录的顺序。",
    };
  }
  if (row.installs.length && !row.installs.some((item) => item.inPath)) {
    return {
      reason: "命令不在 PATH 中",
      action: "如何修复",
      retry: false,
      advice: row.env.wsl || row.env.name === "Linux"
        ? `在 ${row.env.name} 中确认下方的安装路径，将需要的命令所在目录加入该发行版的 PATH，再重新检测。`
        : row.env.name === "macOS"
          ? "请检查命令路径。Fennec 会搜索 PATH、/opt/homebrew/bin 和 /usr/local/bin。"
          : "确认下方的安装路径，在 Windows 环境变量中将需要的命令所在目录加入用户 Path。重新启动 Fennec 后再检测。",
    };
  }
  const timedOut = row.installs.some((item) => item.problem?.includes("超时"));
  return {
    reason: timedOut ? "命令检测超时" : "无法获取版本",
    action: "重新检测",
    retry: true,
    advice:
      "在对应环境的终端运行下方的检测命令，核对输出和错误信息。确认命令能正常返回版本后，再重新检测。",
  };
}

export function matchesSearch(
  row: Row,
  query: string,
  categoryLabel?: (value: string) => string,
) {
  const q = query.trim().toLowerCase();
  return (
    !q ||
    [
      row.name,
      row.category,
      categoryLabel?.(row.category) ?? "",
      row.env.name,
      ...row.installs.flatMap((i) => [i.target, i.path, i.version]),
    ].some((s) => s.toLowerCase().includes(q))
  );
}
