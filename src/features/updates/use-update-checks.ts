import { useEffect, useRef, useState } from "react";
import { Scanner, type UpdateInfo } from "@/mygo";
import { inventory } from "@/features/managers/management";
import { scanIntervalMinutes, type Snapshot } from "@/lib/auto-scan";
import { waitForForeground } from "@/lib/foreground";
import { signature, type UpdateCheck } from "./updates";

export function useUpdateChecks(
  snapshot: Snapshot | undefined,
  selected: Set<string>,
  paused: boolean,
) {
  const [checks, setChecks] = useState(new Map<string, UpdateCheck>());
  const cache = useRef(new Map<string, UpdateCheck>());
  useEffect(() => {
    if (paused) {
      cache.current.clear();
      setChecks(new Map());
      return;
    }
    if (!snapshot) return;
    let stopped = false;
    const managed = inventory(snapshot.results, selected).managed;
    if (snapshot.cached) {
      const { stamp, checks } = snapshot.cached;
      for (const info of checks) {
        const row = managed.find(
          (r) => r.env.id === info.envId && r.name === info.name,
        );
        if (!row) continue;
        cache.current.set(row.key, {
          signature: signature(row),
          offer: info.command && info.latest ? info : undefined,
          message: info.message,
          expires: stamp + scanIntervalMinutes * 60_000,
        });
      }
      setChecks(new Map(cache.current));
      return;
    }
    const queue = managed.filter((row) => {
      const prev = cache.current.get(row.key);
      return (
        !prev || prev.signature !== signature(row) || prev.expires <= Date.now()
      );
    });
    async function worker() {
      while (!stopped && queue.length) {
        const row = queue.shift()!;
        await waitForForeground();
        if (stopped) return;
        let offer: UpdateInfo | undefined;
        let message = "";
        try {
          const info = await Scanner.checkUpdate(row.env.id, row.name);
          if (
            info.command &&
            info.latest &&
            info.current === row.installs[0].version &&
            info.target === row.installs[0].target &&
            info.path === row.installs[0].path
          )
            offer = info;
          message = info.message || (offer ? "" : "安装信息已改变，请重新检查");
        } catch (error) {
          message = "检查失败，" + String(error);
        }
        if (stopped) return;
        cache.current.set(row.key, {
          signature: signature(row),
          offer,
          message,
          expires:
            Date.now() +
            (message.startsWith("检查失败")
              ? 60000
              : scanIntervalMinutes * 60_000),
        });
        setChecks(new Map(cache.current));
      }
    }
    void Promise.all(Array.from({ length: Math.min(3, queue.length) }, worker));
    return () => {
      stopped = true;
    };
  }, [snapshot, selected, paused]);
  return { checks };
}
