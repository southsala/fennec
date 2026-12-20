import {
  OperationProgress,
  OperationStatus,
  RetryButton,
  useOperations,
} from "./operation-progress";
import { useI18n } from "@/i18n";
import { useEffect, useRef, useState } from "react";
import { waitForForeground } from "./foreground";
import { Download } from "lucide-react";
import { Scanner, type UpdateInfo } from "./mygo";
import { scanIntervalMinutes, type Snapshot } from "./auto-scan";
import { inventory } from "./management";
import { signature, toolLabel, type UpdateCheck } from "./updates";
import { Button } from "@/components/ui/button";
import {
  SheetHeader,
  SheetTitle,
  SheetDescription,
  SheetPanel,
  SheetFooter,
  SheetClose,
} from "@/components/ui/sheet";
import { Mark } from "./marks";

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

export function UpdateDescription({
  names,
  kind,
}: {
  names: string[];
  kind: "packages" | "managers";
}) {
  const { t } = useI18n();
  const unique = [...new Set(names)];
  const preview =
    unique.slice(0, 3).join(t("、")) + (unique.length > 3 ? t(" 等") : "");
  return (
    <span className="flex min-w-0 items-center gap-2 text-sm">
      <span className="shrink-0 font-medium">
        {t(
          kind === "packages"
            ? "共 {count} 个软件包可更新"
            : "共 {count} 个包管理器可更新",
          { count: names.length },
        )}
      </span>
      <span className="truncate text-muted-foreground" title={preview}>
        {preview}
      </span>
    </span>
  );
}

export function UpdateSummary({
  items,
  onUpdate,
}: {
  items: UpdateInfo[];
  onUpdate: (items: UpdateInfo[]) => void;
}) {
  const { t } = useI18n();
  if (!items.length) return null;
  return (
    <div className="update-summary">
      <UpdateDescription names={items.map(toolLabel)} kind="managers" />
      <Button
        size="sm"
        variant="outline"
        onClick={() => onUpdate(items)}
      >
        <Download data-icon="inline-start" />
        {t("全部更新")}
      </Button>
    </div>
  );
}

export function UpdatePanel({
  items,
  running,
  onRunning,
}: {
  items: UpdateInfo[];
  running: boolean;
  onRunning: (value: boolean) => void;
}) {
  const { t, msg } = useI18n();
  const { results, active, failed, review, retry, confirm, done } =
    useOperations(
      items,
      onRunning,
      async (item) => "已更新至 " + (await Scanner.applyUpdate(item)),
    );
  const failures = failed.length;
  return (
    <>
      <SheetHeader>
        <SheetTitle>
          {review.size && failures
            ? t("核对后重试")
            : done
              ? t("更新结果")
              : running
                ? t("正在更新")
                : t("更新包管理器")}
        </SheetTitle>
        <SheetDescription>
          {done
            ? t("{ok} 项成功，{failed} 项未完成。", {
                ok: results.length - failures,
                failed: failures,
              })
            : running
              ? t("逐项执行并核对版本，请勿关闭 Fennec。")
              : t(
                  "确认后将通过以下命令更新所列工具。请先结束正在使用这些工具的任务。",
                )}
        </SheetDescription>
      </SheetHeader>
      <SheetPanel key={review.size ? "review" : "execution"}>
        {(running || done) && (
          <OperationProgress
            results={results}
            name={active >= 0 ? toolLabel(items[active]) : undefined}
          />
        )}
        <div className="divide-y" aria-live="polite">
          {items.map(
            (item, i) =>
              (!review.size || review.has(i)) && (
                <section
                  key={item.envId + ":" + item.name}
                  className="space-y-2 py-4 first:pt-0"
                >
                  <div className="flex items-center gap-2">
                    <Mark name={item.name} />
                    <strong className="text-base font-semibold wrap-anywhere">
                      {toolLabel(item)}
                    </strong>
                    {!review.size && (
                      <OperationStatus
                        result={results[i]}
                        active={active === i}
                      />
                    )}
                  </div>
                  <div className="text-sm tabular-nums">
                    {item.current} → {item.latest}
                  </div>
                  <details
                    className="command-details"
                    key={review.size ? "review" : "run"}
                    open={!!review.size || results[i]?.ok === false}
                  >
                    <summary>{t("查看命令")}</summary>
                    <div className="select-text wrap-anywhere text-caption text-muted-foreground">
                      {item.path}
                      {item.executable !== item.path && (
                        <div>
                          {t("通过 {path} 更新", { path: item.executable })}
                        </div>
                      )}
                    </div>
                    <code className="block select-text wrap-anywhere rounded-lg bg-muted p-3 text-sm">
                      {item.command}
                    </code>
                    {item.command.startsWith("scoop update") && (
                      <p className="text-sm text-muted-foreground">
                        {t("Scoop 可能同时刷新软件源索引。")}
                      </p>
                    )}
                    {item.command.startsWith("mise upgrade") && (
                      <p className="text-sm text-muted-foreground">
                        {item.name === "Go Modules" && t("将更新 Go 工具链。")}
                        {t("遵循 mise 已配置的版本范围，保留旧版安装。")}
                      </p>
                    )}
                  </details>
                  {results[i] && (
                    <p
                      className={
                        results[i].ok
                          ? "text-sm"
                          : "break-words text-sm text-destructive-foreground"
                      }
                    >
                      {msg(results[i].message)}
                    </p>
                  )}
                  {done && failures > 1 && results[i]?.ok === false && (
                    <RetryButton retry={() => retry(i)} />
                  )}
                </section>
              ),
          )}
        </div>
      </SheetPanel>
      <SheetFooter>
        {done && failures > 0 && (
          <RetryButton retry={() => retry()} count={failures} />
        )}
        {!running && (
          <SheetClose render={<Button variant="outline" />}>
            {done ? t("完成") : t("取消")}
          </SheetClose>
        )}
        {!done && (
          <Button onClick={confirm} disabled={running}>
            {running
              ? t("正在更新 {index} / {total}", {
                  index: Math.min(
                    active < 0 ? items.length : active + 1,
                    items.length,
                  ),
                  total: items.length,
                })
              : t("确认更新（{count}）", { count: review.size })}
          </Button>
        )}
      </SheetFooter>
    </>
  );
}
