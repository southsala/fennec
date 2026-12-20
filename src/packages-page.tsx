import { StateArt } from "./visuals";
import { PackageArt } from "./install-art";
import {
  OperationProgress,
  OperationStatus,
  RetryButton,
  useOperations,
} from "./operation-progress";
import { useI18n } from "@/i18n";
import { waitForForeground } from "./foreground";
import type { Snapshot } from "./auto-scan";
import { UpdateDescription } from "./update-panel";
import { createPortal } from "react-dom";
import { useEffect, useState, useRef } from "react";
import {
  Download,
  RefreshCw,
  Trash2,
  Plus,
  CheckCircle2,
  TriangleAlert,
  Info,
} from "lucide-react";
import { PackageInstall, requestFor } from "./package-change";
import {
  PackageDetails,
  LicenseBadge,
  displayCommand,
  type Item,
  location,
} from "./package-details";
import { scheduleLicense, useKnownInfo } from "./package-info";
import { Scanner, type PackageList } from "./mygo";
import { Mark, SystemMark, EnvironmentName } from "./marks";
import type { packageScope, Row } from "./management";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogPopup,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogPanel,
  DialogFooter,
} from "@/components/ui/dialog";
import {
  Empty,
  EmptyHeader,
  EmptyTitle,
  EmptyDescription,
} from "@/components/ui/empty";
import { Menu, MenuTrigger, MenuPopup, MenuItem } from "@/components/ui/menu";
import {
  Table,
  TableBody,
  TableHeader,
  TableHead,
  TableRow,
  TableCell,
} from "@/components/ui/table";

type Review = {
  action: "remove" | "update" | "upgrade" | "activate";
  items: Item[];
};
type Props = {
  refreshTarget: HTMLDivElement | null;
  inventory: ReturnType<typeof usePackages>;
  scope: ReturnType<typeof packageScope>;
  manager: string;
  query: string;
  onManage: () => void;
  onReset: () => void;
  onRunning: (busy: boolean) => void;
};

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
          list = await Scanner.packages(id, name);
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

export function PackagesPage({
  refreshTarget,
  inventory,
  scope,
  manager,
  query,
  onManage,
  onReset,
  onRunning,
}: Props) {
  const { t, msg, locale } = useI18n();
  const { data, pending, refresh } = inventory;
  const { sources } = scope;
  const loading = pending && !sources.some((row) => data[row.key]);
  const [detail, setDetail] = useState<Item>();
  const [installing, setInstalling] = useState(false);
  const [review, setReview] = useState<Review>();
  const { install } = scope;
  if (!sources.length)
    return (
      <Empty className="package-card flex-1">
        <EmptyHeader>
          <StateArt kind="setup" />
          <EmptyTitle>{t("当前环境没有可用的软件包来源")}</EmptyTitle>
        </EmptyHeader>
        <Button variant="outline" onClick={onManage}>
          {t("选择包管理器")}
        </Button>
      </Empty>
    );
  const needle = query.trim().toLocaleLowerCase();
  const active = scope.active;
  const entries = active.flatMap((source) => {
    const list = data[source.key];
    return (list?.items ?? []).map((p, index) => ({
      ...p,
      source,
      key: source.key + ":" + index,
      scope: list.scope,
      warning: list.warning,
    }));
  });
  const matches = entries.filter(
    (p) =>
      !needle ||
      [
        p.id,
        p.name,
        p.version,
        p.latest,
        p.source.name,
        location(p.source),
      ].some((s) => s.toLocaleLowerCase().includes(needle)),
  );
  const alphabet = new Intl.Collator(locale, { numeric: true });
  matches.sort(
    (a, b) =>
      Number(!!b.update) - Number(!!a.update) ||
      alphabet.compare(a.name, b.name),
  );
  const updates = matches.filter((p) => p.update);
  const warnings = active.filter(
    (s) => data[s.key]?.warning || data[s.key]?.failed,
  );
  const readFailed = active.some((s) => data[s.key]?.failed);
  const current =
    !pending &&
    !needle &&
    !warnings.length &&
    !updates.length &&
    matches.length > 0 &&
    active.every((s) => data[s.key]) &&
    matches.every((p) => p.latest && p.latest === p.version);
  const emptyInstall =
    !loading &&
    !matches.length &&
    !needle &&
    !warnings.length &&
    install.available;
  return (
    <>
      <div className="inventory-toolbar flex flex-wrap items-center gap-2">
        {current && (
          <span className="status-tag good">
            <CheckCircle2 size={14} />
            {t("已是最新版本")}
          </span>
        )}
        {(manager === "Conan" || needle) && (
          <span className="text-sm text-muted-foreground">
            {manager === "Conan" ? t("本地缓存") : t("搜索结果")} ·{" "}
            {matches.length}
          </span>
        )}
        <div className="ml-auto flex items-center gap-2">
          {warnings.length > 0 && (
            <Menu>
              <MenuTrigger
                render={
                  <Button
                    variant="ghost"
                    size="sm"
                    className="text-warning-foreground"
                    aria-label={t("查看来源提示")}
                  />
                }
              >
                <TriangleAlert />
                {warnings.length}
              </MenuTrigger>
              <MenuPopup align="end" className="max-w-80">
                {warnings.map((s) => (
                  <MenuItem key={s.key} onClick={onManage}>
                    <span>
                      {s.name} · <EnvironmentName env={s.env} />
                      <br />
                      {msg(data[s.key].warning)}
                    </span>
                  </MenuItem>
                ))}
              </MenuPopup>
            </Menu>
          )}
          {refreshTarget &&
            createPortal(
              <Button
                variant="ghost"
                size="icon"
                aria-label={t("刷新软件包")}
                title={pending ? t("正在读取软件包") : t("刷新软件包")}
                disabled={pending}
                onClick={refresh}
              >
                <RefreshCw className={pending ? "animate-spin" : ""} />
              </Button>,
              refreshTarget,
            )}
          {install.available && !emptyInstall && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => setInstalling(true)}
            >
              <Plus />
              {t("安装软件")}
            </Button>
          )}
          {updates.length > 0 && (
            <Button
              size="sm"
              variant="outline"
              disabled={pending}
              onClick={() => setReview({ action: "update", items: updates })}
            >
              <Download data-icon="inline-start" />
              {t("全部更新")}
            </Button>
          )}
        </div>
      </div>
      {!loading && updates.length > 0 && (
        <UpdateDescription
          names={updates.map((item) => item.name || item.id)}
          kind="packages"
        />
      )}
      {!matches.length ? (
        loading ? (
          <Empty role="status">
            <StateArt kind="scan" />
            <EmptyTitle>{t("正在读取软件包…")}</EmptyTitle>
          </Empty>
        ) : (
          <Empty className="package-card flex-1">
            <EmptyHeader>
              <StateArt
                kind={readFailed ? "offline" : needle ? "search" : "empty"}
              />
              <EmptyTitle>
                {readFailed
                  ? t("暂时无法读取软件包")
                  : needle
                    ? t("没有匹配的软件包")
                    : t("没有已安装的软件包")}
              </EmptyTitle>
              {warnings.length > 0 && (
                <EmptyDescription>
                  {warnings
                    .map((s) => s.name + " · " + msg(data[s.key].warning))
                    .join(t("；"))}
                </EmptyDescription>
              )}
            </EmptyHeader>
            {needle && !readFailed ? (
              <Button variant="outline" onClick={onReset}>
                {t("清除搜索")}
              </Button>
            ) : warnings.length ? (
              <Button variant="outline" onClick={refresh} disabled={pending}>
                <RefreshCw />
                {t("重试")}
              </Button>
            ) : install.available ? (
              <Button onClick={() => setInstalling(true)}>
                <Plus />
                {t("安装软件")}
              </Button>
            ) : (
              <Button variant="outline" onClick={onManage}>
                {t("选择包管理器")}
              </Button>
            )}
          </Empty>
        )
      ) : (
        <PackageTable
          key={JSON.stringify([manager, needle])}
          items={matches}
          showEnvironment={!!manager}
          onDetail={setDetail}
          open={setReview}
        />
      )}
      <PackageDetails
        item={detail}
        onClose={() => setDetail(undefined)}
        onReview={(action, item) => setReview({ action, items: [item] })}
      />
      {installing && (
        <PackageInstall
          sources={install.sources}
          manager={manager}
          initialKey={install.initialKey}
          inventory={data}
          onClose={() => setInstalling(false)}
          onRefresh={refresh}
          onRunning={onRunning}
        />
      )}
      {review && (
        <PackageDialog
          review={review}
          onClose={() => setReview(undefined)}
          onRunning={onRunning}
          refresh={() => {
            setDetail(undefined);
            refresh();
          }}
        />
      )}
    </>
  );
}

function PackageName({ item, onDetail }: { item: Item; onDetail: () => void }) {
  const info = useKnownInfo(item);
  const cancel = useRef<(() => void) | undefined>(undefined);
  const stop = () => {
    cancel.current?.();
    cancel.current = undefined;
  };
  function start() {
    stop();
    cancel.current = scheduleLicense(item);
  }
  useEffect(() => stop, [item]);
  return (
    <div className="flex min-w-0 max-w-full flex-wrap items-center gap-x-1.5 gap-y-0.5">
      <button
        className="min-w-0 line-clamp-2 whitespace-normal wrap-anywhere text-left font-medium text-package hover:underline"
        title={item.name}
        onClick={onDetail}
        onMouseEnter={start}
        onMouseLeave={stop}
        onFocus={start}
        onBlur={stop}
      >
        {item.name}
      </button>
      <LicenseBadge item={item} info={info} compact />
    </div>
  );
}

function PackageTable({
  items,
  showEnvironment,
  onDetail,
  open,
}: {
  items: Item[];
  showEnvironment: boolean;
  onDetail: (item: Item) => void;
  open: (review: Review) => void;
}) {
  const { t, msg } = useI18n();
  const [limit, setLimit] = useState(100);
  return (
    <div className="package-card inventory-list">
      <Table className="table-fixed" aria-label={t("软件包列表")}>
        <TableHeader>
          <TableRow>
            <TableHead>{t("软件包")}</TableHead>
            <TableHead className="w-32 min-[1080px]:w-[20%]">
              {t("当前版本")}
            </TableHead>
            <TableHead className="w-[13%]">{t("最新版本")}</TableHead>
            <TableHead className="w-40 min-[1080px]:w-[21%]">
              {showEnvironment ? t("运行环境") : t("来源")}
            </TableHead>
            <TableHead
              className={
                items.some((item) => item.activate)
                  ? "w-28 text-center"
                  : "w-20 text-center"
              }
            >
              {t("操作")}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.slice(0, limit).map((p) => {
            const detail = () => onDetail(p);
            return (
              <TableRow key={p.key}>
                <TableCell>
                  <PackageName item={p} onDetail={detail} />
                  {p.id !== p.name && (
                    <div
                      className="truncate text-muted-foreground text-sm"
                      title={p.id}
                    >
                      {p.id}
                    </div>
                  )}
                </TableCell>
                <TableCell
                  className="whitespace-normal wrap-anywhere tabular-nums"
                  title={p.version}
                >
                  <div className="flex min-w-0 items-center gap-1">
                    <span className="min-w-0" title={p.version}>
                      {p.version}
                    </span>
                    {(p.update || p.upgrade) && (
                      <Button
                        size="icon-xs"
                        variant="outline"
                        className="manager-update"
                        aria-label={
                          p.latest
                            ? t("更新 {name} 至 {version}", {
                                name: p.name,
                                version: p.latest,
                              })
                            : t("更新 {name}", { name: p.name })
                        }
                        title={
                          p.latest
                            ? t("更新至 {version}", { version: p.latest })
                            : t("更新")
                        }
                        onClick={() =>
                          open({
                            action: p.update ? "update" : "upgrade",
                            items: [p],
                          })
                        }
                      >
                        <Download />
                      </Button>
                    )}
                  </div>
                </TableCell>
                <TableCell
                  className="whitespace-normal wrap-anywhere tabular-nums"
                  title={p.latest || undefined}
                >
                  {p.latest ? (
                    <span
                      className={
                        p.update ? "text-success-foreground font-bold" : ""
                      }
                    >
                      {p.latest}
                    </span>
                  ) : (
                    <span className="text-muted-foreground">—</span>
                  )}
                </TableCell>
                <TableCell>
                  <div className="flex items-center gap-2.5">
                    {showEnvironment ? (
                      <>
                        <SystemMark env={p.source.env} />
                        <EnvironmentName env={p.source.env} />
                      </>
                    ) : (
                      <>
                        <Mark name={p.source.name} />
                        <div className="min-w-0" title={location(p.source)}>
                          <div className="truncate">{p.source.name}</div>
                          <div className="flex items-center text-sm text-muted-foreground">
                            <EnvironmentName env={p.source.env} />
                          </div>
                        </div>
                      </>
                    )}
                  </div>
                </TableCell>
                <TableCell>
                  <div className="flex items-center justify-end gap-1 text-muted-foreground">
                    {p.activate && (
                      <Button
                        size="icon-sm"
                        variant="ghost"
                        title={t("设为默认")}
                        aria-label={t("将 {name} 设为默认", { name: p.name })}
                        onClick={() => open({ action: "activate", items: [p] })}
                      >
                        <CheckCircle2 />
                      </Button>
                    )}
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      title={t("详情")}
                      aria-label={t("查看 {name} 详情", { name: p.name })}
                      onClick={detail}
                    >
                      <Info />
                    </Button>
                    <span
                      className="inline-flex"
                      title={
                        p.remove
                          ? t("卸载")
                          : msg(p.reason) || t("此软件包不支持卸载")
                      }
                    >
                      <Button
                        size="icon-sm"
                        variant="ghost"
                        disabled={!p.remove}
                        className="hover:bg-destructive/10 hover:text-destructive-foreground"
                        aria-label={t("卸载 {name}", { name: p.name })}
                        onClick={() => open({ action: "remove", items: [p] })}
                      >
                        <Trash2 />
                      </Button>
                    </span>
                  </div>
                </TableCell>
              </TableRow>
            );
          })}
          {items.length > limit && (
            <TableRow>
              <TableCell colSpan={5} className="text-center">
                <Button
                  variant="ghost"
                  onClick={() => setLimit((n) => n + 100)}
                >
                  {t("显示更多（剩余 {count} 个）", {
                    count: items.length - limit,
                  })}
                </Button>
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  );
}

function PackageDialog({
  review,
  onClose,
  onRunning,
  refresh,
}: {
  review: Review;
  onClose: () => void;
  onRunning: Props["onRunning"];
  refresh: () => void;
}) {
  const { t, msg } = useI18n();
  const { items, action } = review;
  const remove = action === "remove";
  const commandFor = (p: Item) =>
    remove
      ? p.remove
      : action === "activate"
        ? p.activate
        : action === "upgrade"
          ? p.upgrade
          : p.update;
  const activate = action === "activate";

  const manager = items[0].source.name;
  let notice = t("请核对来源和版本。更新可能同时变更相关依赖。");
  if (action === "activate")
    notice = t(
      "这会更改当前环境的默认版本。项目单独指定的版本仍然优先，已有终端可能需要重新打开。",
    );
  if (remove)
    notice =
      manager === "Go Modules"
        ? t("将把程序移出 GOBIN，完成后显示备份路径。")
        : t("卸载可能影响依赖此软件包的应用，完成后无法撤销。");
  if (action === "upgrade")
    notice =
      (
        {
          asdf: t("安装最新版本，保留已安装的版本和当前选择。"),
          mise: items[0].upgrade.startsWith("mise upgrade")
            ? t("按全局配置的版本范围升级，并保留原有版本。")
            : t("安装最新版本，保留已安装的版本和当前选择。"),
          Conan: t("刷新当前引用的缓存。切换版本请通过安装指定新的引用。"),
          rustup: t("同步此工具链的当前频道，不更改默认工具链。"),
          vcpkg: t("按已安装的目标平台升级端口，可能重新构建相关依赖。"),
        } as Record<string, string>
      )[manager] ??
      t("由包管理器解析最新版本，可能调整依赖。执行后将重新读取实际版本。");
  const {
    running,
    results,
    active,
    failed,
    completed,
    review: queue,
    retry,
    confirm,
    done,
  } = useOperations(
    items,
    (v) => {
      onRunning(v);
      if (!v) refresh();
    },
    (p) =>
      Scanner.applyPackage({
        ...requestFor(p.source, action, p.id, p.version, p.latest),
        command: commandFor(p),
      }),
  );
  const canRetry = !remove && !activate && done && failed.length > 0;
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !running) onClose();
      }}
    >
      <DialogPopup className="package-dialog max-w-xl" showCloseButton={false}>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            {remove ? (
              <Trash2 className="text-destructive-foreground" size={20} />
            ) : activate ? (
              <CheckCircle2 size={20} />
            ) : (
              <Download size={20} className="text-primary" />
            )}
            {queue.size && failed.length
              ? t("核对后重试")
              : activate
                ? done
                  ? t("切换结果")
                  : t("设为默认版本")
                : done
                  ? remove
                    ? t("卸载结果")
                    : t("更新结果")
                  : items.length === 1
                    ? remove
                      ? t("卸载软件包")
                      : t("更新软件包")
                    : t(
                        remove
                          ? "卸载{count} 个软件包"
                          : "更新{count} 个软件包",
                        { count: items.length },
                      )}
          </DialogTitle>
          <DialogDescription aria-live="polite">
            {running
              ? t(
                  remove
                    ? "正在卸载第 {index} 项，共 {total} 项，请勿关闭窗口。"
                    : activate
                      ? "正在设置默认版本，请勿关闭窗口。"
                      : "正在更新第 {index} 项，共 {total} 项，请勿关闭窗口。",
                  {
                    index: Math.min(completed + 1, items.length),
                    total: items.length,
                  },
                )
              : done
                ? t("成功 {ok} 项，失败 {failed} 项。", {
                    ok: items.length - failed.length,
                    failed: failed.length,
                  })
                : notice}
          </DialogDescription>
        </DialogHeader>
        <DialogPanel key={queue.size ? "review" : "run"} className="divide-y">
          {(running || done) && !remove && !activate && (
            <OperationProgress
              results={results}
              name={active >= 0 ? items[active].name : undefined}
            />
          )}
          {items.map((p, index) => {
            if (queue.size && !queue.has(index)) return null;
            const result = results[index];
            return (
              <div
                className="flex flex-col gap-2 py-3 select-text wrap-anywhere"
                key={p.key}
              >
                <div className="flex items-center gap-2">
                  <PackageArt id={p.id} />
                  <strong className="font-semibold text-base">{p.name}</strong>
                  {!queue.size && (
                    <OperationStatus
                      result={result}
                      active={index === active}
                    />
                  )}
                </div>
                <div className="source-option flex flex-wrap items-center gap-2 text-caption text-muted-foreground">
                  <Mark name={p.source.name} />
                  {p.version}
                  {action === "update" && p.latest && " → " + p.latest}
                  {" · " + p.source.name + " · "}
                  <EnvironmentName env={p.source.env} />
                </div>
                {!done &&
                  !p.source.env.wsl &&
                  p.source.env.name === "macOS" &&
                  (p.source.name === "mas" ||
                    (p.source.name === "Homebrew" &&
                      p.id.startsWith("cask:"))) && (
                    <p className="text-muted-foreground">
                      {t("确认后将在终端运行，请按提示完成授权。")}
                    </p>
                  )}
                {p.name !== p.id && (
                  <div className="text-muted-foreground">{p.id}</div>
                )}
                <details
                  key={queue.size ? "review" : "run"}
                  className="command-details"
                  open={!!queue.size || result?.ok === false}
                >
                  <summary>{t("查看命令")}</summary>
                  <code className="block rounded-lg bg-muted p-3 text-sm">
                    {msg(displayCommand(p, commandFor(p)))}
                  </code>
                </details>
                {canRetry && failed.length > 1 && result?.ok === false && (
                  <div>
                    <RetryButton retry={() => retry(index)} />
                  </div>
                )}
                {result && (
                  <p
                    className={
                      result.ok
                        ? "text-success-foreground"
                        : "text-destructive-foreground"
                    }
                  >
                    {msg(result.message)}
                  </p>
                )}
              </div>
            );
          })}
        </DialogPanel>
        <DialogFooter>
          {canRetry && (
            <RetryButton count={failed.length} retry={() => retry()} />
          )}
          <Button variant="outline" disabled={running} onClick={onClose}>
            {done ? t("完成") : t("取消")}
          </Button>
          {!done && (
            <Button
              variant={remove ? "destructive" : "default"}
              loading={running}
              onClick={confirm}
            >
              {remove
                ? t("确认卸载")
                : activate
                  ? t("确认设为默认")
                  : t("确认更新")}
            </Button>
          )}
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  );
}
