import { useEffect, useRef, useState } from "react";
import { Packages, type PackageList } from "@/mygo";
import type { Row } from "@/features/managers/management";
import type { Snapshot } from "@/lib/auto-scan";
import { waitForForeground } from "@/lib/foreground";

export function usePackages(
  sources: Row[],
  enabled: boolean,
  snapshot?: Snapshot,
) {
  const identity = JSON.stringify(
    sources
      .map((row) => [
        row.key,
        row.env.id,
        row.name,
        JSON.stringify([row.status, row.installs]),
      ])
      .sort(([a], [b]) => a.localeCompare(b)),
  );
  const [revision, setRevision] = useState(0);
  const [data, setData] = useState<Record<string, PackageList>>({});
  const [pending, setPending] = useState(true);
  const previous = useRef<{
    snapshot: Snapshot;
    revision: number;
    signatures: Map<string, string>;
  }>(undefined);
  useEffect(() => {
    if (!enabled || !snapshot) return;
    let stopped = false;
    const rows: [string, string, string, string][] = JSON.parse(identity);
    const signatures = new Map(rows.map(([key, , , sig]) => [key, sig]));
    const prior = previous.current;
    const next: Record<string, PackageList> = {};
    function commit(waiting = false) {
      if (stopped || !snapshot) return;
      previous.current = { snapshot, revision, signatures };
      setData(next);
      setPending(waiting);
    }
    if (snapshot.cached && !prior) {
      for (const { envId, name, list } of snapshot.cached.packages) {
        const key = JSON.stringify([envId, name]);
        if (signatures.has(key)) next[key] = list;
      }
      commit(snapshot.cached.incomplete);
      return;
    }
    const queue = rows.filter(([key, , , sig]) => {
      if (
        prior?.snapshot === snapshot &&
        prior.revision === revision &&
        prior.signatures.get(key) === sig &&
        data[key]
      ) {
        next[key] = data[key];
        return false;
      }
      return true;
    });
    if (!queue.length) {
      commit();
      return;
    }
    setPending(true);
    async function worker() {
      while (!stopped && queue.length) {
        const [key, id, name, sig] = queue.shift()!;
        await waitForForeground();
        if (stopped) return;
        let list: PackageList;
        try {
          list = await Packages.list(id, name);
        } catch (error) {
          list = {
            items: [],
            failed: true,
            scope: "",
            warning: String(error).replace(/^Error: /, ""),
          };
        }
        const last = prior?.signatures.get(key) === sig ? data[key] : undefined;
        next[key] =
          list.failed && last?.items.length && !last.failed
            ? {
                ...last,
                warning: "读取失败，显示上次保存的清单。" + list.warning,
              }
            : list;
      }
    }
    // Publish one coherent inventory so the table and sidebar change together.
    void Promise.all(
      Array.from({ length: Math.min(3, queue.length) }, worker),
    ).then(() => commit());
    return () => {
      stopped = true;
    };
  }, [identity, revision, enabled, snapshot]);
  return {
    data,
    pending: enabled && sources.length > 0 && pending,
    refresh: () => setRevision((n) => n + 1),
  };
}
