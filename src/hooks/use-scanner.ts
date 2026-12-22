import { useEffect, useRef, useState } from "react";
import { Scanner, type Tool } from "@/mygo";
import type { Translator } from "@/i18n";
import type { Row } from "@/features/managers/management";
import { startAutoScan, type Snapshot } from "@/lib/auto-scan";
import { watchForeground, waitForForeground } from "@/lib/foreground";

export function useScanner(
  includeWSL: boolean,
  selected: ReadonlySet<string>,
  updating: boolean,
  t: Translator,
  setNote: (note: string) => void,
) {
  const [tools, setTools] = useState<Tool[]>([]);
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [failure, setFailure] = useState("");
  const { envs = [], results = [] } = snapshot ?? {};
  const warning = failure || snapshot?.warning;
  const initial = !snapshot && !failure;
  const [env, setEnv] = useState("");
  const restoreOnStart = useRef(true);
  const scan = useRef<ReturnType<typeof startAutoScan> | null>(null);
  const [checking, setChecking] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [rechecking, setRechecking] = useState(false);

  useEffect(() => {
    void Scanner.catalog()
      .then((catalog) =>
        setTools(catalog.filter((tool) => tool.name !== "DPKG")),
      )
      .catch(() => setTools([]));
  }, []);
  useEffect(() => {
    if (updating) return;
    const controller = startAutoScan(
      {
        restore: restoreOnStart.current
          ? () => Scanner.cachedInventory(includeWSL, [...selected])
          : undefined,
        list: () => Scanner.list(includeWSL),
        inspect: async (id) => {
          await waitForForeground();
          if (scan.current !== controller) throw Error(t("扫描已停止"));
          return Scanner.inspect(id);
        },
      },
      watchForeground,
      (next) => {
        setSnapshot(next);
        setRechecking(false);
        setFailure("");
        setEnv((current) =>
          next.envs.some((e) => e.id === current) ? current : "",
        );
      },
      (message) => {
        setFailure(message);
        setRechecking(false);
      },
    );
    restoreOnStart.current = false;
    scan.current = controller;
    return () => {
      scan.current = null;
      controller.stop();
    };
  }, [updating, includeWSL]);

  async function recheck(row: Row) {
    const controller = scan.current;
    if (!controller || checking) return;
    setNote("");
    setChecking(row.key);
    const next = await controller.refresh();
    setChecking(null);
    if (controller !== scan.current) return;
    const result = next?.results.find((r) => r.env.id === row.env.id);
    const tool = result?.managers.find((m) => m.name === row.name);
    if (!result || result.error)
      setNote(t("{name} 检测失败，请稍后重试", { name: row.env.name }));
    else if (!tool) setNote(t("未检测到 {name}", { name: row.name }));
    else
      setNote(
        tool.status === "ok"
          ? t("{name} 已恢复正常", { name: row.name })
          : t(
              tool.status === "conflict"
                ? "{name} 仍有安装冲突"
                : "{name} 仍有检测异常",
              { name: row.name },
            ),
      );
  }

  async function rescan() {
    setRefreshing(true);
    try {
      await scan.current?.refresh();
    } finally {
      setRefreshing(false);
    }
  }

  function clearEnvironment() {
    setSnapshot(undefined);
    setFailure("");
    setEnv("");
  }

  return {
    tools,
    snapshot,
    envs,
    results,
    warning,
    initial,
    env,
    setEnv,
    clearEnvironment,
    checking,
    recheck,
    refreshing,
    rescan,
    rechecking,
    waitForRescan: () => setRechecking(true),
    refresh: () => scan.current?.refresh(),
  };
}
