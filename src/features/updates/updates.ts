import type { UpdateInfo } from "@/mygo";
import type { Row } from "@/features/managers/management";

export type UpdateCheck = {
  signature: string;
  message: string;
  offer?: UpdateInfo;
  expires: number;
};

export function signature(row: Row) {
  const first = row.installs[0];
  return JSON.stringify([
    row.key,
    row.status,
    first.path,
    first.target,
    first.version,
  ]);
}

export function currentCheck(row: Row, checks: Map<string, UpdateCheck>) {
  const item = checks.get(row.key);
  return row.managed && item?.signature === signature(row) ? item : undefined;
}

export function availableUpdates(
  rows: Row[],
  checks: Map<string, UpdateCheck>,
) {
  return rows.flatMap((row) => {
    const offer = currentCheck(row, checks)?.offer;
    return offer ? [offer] : [];
  });
}

export function toolLabel(item: UpdateInfo) {
  return item.envId.startsWith("wsl:")
    ? item.name + " · WSL " + item.envId.slice(4)
    : item.name;
}

export type Outcome = { ok: boolean; message: string };

export function retryIndices(results: (Outcome | undefined)[], index?: number) {
  return results.flatMap((result, i) =>
    result && !result.ok && (index === undefined || i === index) ? [i] : [],
  );
}

export async function updateSequentially<T>(
  items: T[],
  apply: (item: T) => Promise<string>,
  report: (result: Outcome, item: T) => void,
) {
  for (const item of items) {
    let outcome: Outcome;
    try {
      outcome = { ok: true, message: await apply(item) };
    } catch (error) {
      outcome = { ok: false, message: String(error).replace(/^Error: /, "") };
    }
    report(outcome, item);
  }
}
