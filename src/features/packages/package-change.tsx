import { StateArt } from "@/components/shared/visuals";
import { useI18n } from "@/i18n";
import { useState, useEffect, useRef } from "react";
import {
  InstallArt,
  PackageArt,
  suggestions,
} from "@/components/shared/install-art";
import {
  ChevronDown,
  Search,
  ArrowUpRight,
  X,
  Download,
  CheckCircle2,
  Terminal,
  ArrowLeft,
  LoaderCircle,
  SearchX,
} from "lucide-react";
import {
  Packages,
  type PackageRequest,
  type PackageList,
  type PackageMatch,
  type PackagePlan,
} from "@/mygo";
import { installedIDs, type Row } from "@/features/managers/management";
import { Mark, EnvironmentName } from "@/components/shared/marks";
import { InstallVersion } from "./install-version";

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
  Menu,
  MenuTrigger,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
} from "@/components/ui/menu";

export function requestFor(
  source: Row,
  action: string,
  id: string,
  version = "",
  latest = "",
): PackageRequest {
  const install = source.installs[0];
  return {
    envId: source.env.id,
    manager: source.name,
    path: install.path,
    target: install.target,
    id,
    version,
    latest,
    action,
    command: "",
  };
}

export function PackageInstall({
  sources,
  manager,
  initialKey,
  inventory,
  onClose,
  onRunning,
  onRefresh,
}: {
  sources: Row[];
  manager: string;
  initialKey: string;
  inventory: Record<string, PackageList>;
  onClose: () => void;
  onRunning: (running: boolean) => void;
  onRefresh: () => void;
}) {
  const { t, msg } = useI18n();
  const [key, setKey] = useState(initialKey);
  const source = sources.find((s) => s.key === key);
  const [query, setQuery] = useState("");
  const [composing, setComposing] = useState(false);
  const [attempt, retry] = useState(0);
  const [response, setResponse] = useState<{
    token: string;
    items: PackageMatch[];
    error?: string;
  }>();
  const input = useRef<HTMLInputElement>(null);
  const [review, setReview] = useState<{
    req: PackageRequest;
    plan: PackagePlan;
    source: Row;
  }>();
  function chooseSource(v: string) {
    setKey(v);
    setComposing(false);
    setError("");
    setQuery("");
    setResponse(undefined);
    requestAnimationFrame(() => input.current?.focus());
  }
  function search(v: string) {
    setQuery(v);
    setError("");
    input.current?.focus();
  }
  const [error, setError] = useState("");
  const [running, setRunning] = useState(false);
  const [result, setResult] = useState("");
  const [pending, setPending] = useState("");
  const busy = running || !!pending;
  const term = query.trim();
  const token = JSON.stringify([
    key,
    source?.installs[0].path,
    source?.installs[0].target,
    term,
    attempt,
  ]);
  const current = response?.token === token ? response : undefined;
  const installed = source
    ? installedIDs(source, inventory[key])
    : new Set<string>();
  const multi = source?.name === "mise";
  useEffect(() => {
    if (!source || !term || composing || current || review) return;
    const controller = new AbortController();
    const { signal } = controller;
    const timer = setTimeout(async () => {
      try {
        const items = await Packages.search.with({ signal })(
          requestFor(source, "search", ""),
          term,
        );
        if (!signal.aborted) setResponse({ token, items });
      } catch (e) {
        if (!signal.aborted)
          setResponse({
            token,
            items: [],
            error: String(e).replace(/^Error: /, ""),
          });
      }
    }, 400);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [token, source, term, composing, current, review]);
  async function preview(id: string, version = "") {
    const target = review?.source ?? source;
    if (
      !target ||
      busy ||
      (review ? review.req.id !== id : !current?.items.some((p) => p.id === id))
    )
      return;
    setPending(id);
    setError("");
    try {
      const req = requestFor(target, "install", id, "", version);
      const plan = await Packages.preview(req);
      setReview({
        source: target,
        plan,
        req: { ...req, command: plan.command },
      });
    } catch (e) {
      setError(String(e).replace(/^Error: /, ""));
    } finally {
      setPending("");
    }
  }
  async function apply() {
    if (!review || busy || result || error) return;
    setRunning(true);
    onRunning(true);
    setError("");
    try {
      setResult((await Packages.apply(review.req)) || t("操作已完成"));
    } catch (e) {
      setError(String(e).replace(/^Error: /, ""));
      setReview(undefined);
    } finally {
      setRunning(false);
      onRunning(false);
      onRefresh();
    }
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) onClose();
      }}
    >
      <DialogPopup
        initialFocus={source ? input : undefined}
        className="package-dialog install-dialog max-w-[620px] overflow-hidden"
        showCloseButton={false}
      >
        <DialogHeader>
          {!result && <InstallArt />}
          <DialogTitle className="text-[22px] tracking-tight">
            {result ? t("操作结果") : review ? t("确认安装") : t("安装软件")}
          </DialogTitle>
          <DialogDescription>
            {running
              ? t("正在执行，请勿关闭窗口。")
              : review
                ? t("安装到 {env}", { env: review.source.env.name })
                : source
                  ? t("在 {name} 中搜索软件，确认后再安装。", {
                      name: source.name,
                    })
                  : t("选择要使用的包管理器和环境。")}
          </DialogDescription>
          <Button
            className="absolute right-3 top-3 rounded-full bg-background/60"
            size="icon"
            variant="ghost"
            disabled={busy}
            aria-label={t("关闭")}
            onClick={onClose}
          >
            <X />
          </Button>
        </DialogHeader>
        <DialogPanel className="space-y-4">
          {!review ? (
            !source ? (
              <div className="space-y-3">
                <p className="text-caption text-muted-foreground">
                  {manager && !key
                    ? t("选择 {name} 的安装环境", { name: manager })
                    : t("选择安装来源")}
                </p>
                <div className="grid max-h-[40vh] grid-cols-2 gap-2 overflow-auto">
                  {sources.map((row) => (
                    <button
                      key={row.key}
                      className="install-choice"
                      onClick={() => chooseSource(row.key)}
                    >
                      <Mark name={row.name} />
                      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                        <strong className="font-medium">{row.name}</strong>
                        <span className="text-xs text-muted-foreground">
                          <EnvironmentName env={row.env} />
                        </span>
                      </span>
                      <ArrowUpRight
                        size={15}
                        className="text-muted-foreground"
                      />
                    </button>
                  ))}
                </div>
              </div>
            ) : (
              <div className="flex items-center gap-3 rounded-xl border border-input bg-background p-1.5 shadow-xs focus-within:border-primary/65 focus-within:ring-3 focus-within:ring-primary/10">
                <Search
                  aria-hidden="true"
                  size={18}
                  className="ml-2 text-muted-foreground"
                />
                <input
                  ref={input}
                  className="min-w-0 flex-1 text-sm outline-none"
                  disabled={busy}
                  aria-label={t("搜索软件包")}
                  value={query}
                  maxLength={128}
                  autoComplete="off"
                  onCompositionStart={() => setComposing(true)}
                  onCompositionEnd={() => setComposing(false)}
                  onChange={(e) => search(e.target.value)}
                  placeholder={t("搜索软件名称或包 ID…")}
                />
                {query && (
                  <button
                    disabled={busy}
                    onClick={() => search("")}
                    aria-label={t("清除搜索")}
                    className="rounded-full p-1 text-muted-foreground hover:bg-muted"
                  >
                    <X size={14} />
                  </button>
                )}
                {sources.length === 1 ? (
                  <span className="source-option flex max-w-[48%] items-center gap-2 rounded-lg bg-muted px-3 py-2 text-sm">
                    <Mark name={source.name} />
                    {source.name}
                    <span className="truncate text-muted-foreground">
                      <EnvironmentName env={source.env} />
                    </span>
                  </span>
                ) : (
                  <Menu>
                    <MenuTrigger
                      render={
                        <Button
                          variant="outline"
                          className="max-w-[48%] justify-between border-transparent bg-muted shadow-none"
                          disabled={busy}
                          aria-label={t("选择安装来源")}
                        />
                      }
                    >
                      <span className="source-option flex min-w-0 items-center gap-2">
                        <Mark name={source.name} />
                        {source.name}
                        <span className="truncate text-muted-foreground">
                          <EnvironmentName env={source.env} />
                        </span>
                      </span>
                      <ChevronDown
                        aria-hidden="true"
                        className="text-muted-foreground"
                      />
                    </MenuTrigger>
                    <MenuPopup align="end" className="min-w-60 max-h-64">
                      <MenuRadioGroup value={key} onValueChange={chooseSource}>
                        {sources.map((row) => (
                          <MenuRadioItem
                            closeOnClick
                            className="grid-cols-[.75rem_minmax(0,1fr)]"
                            key={row.key}
                            value={row.key}
                          >
                            <span className="source-option flex items-center gap-2">
                              <Mark name={row.name} />
                              {row.name}
                              <span className="ml-auto truncate text-muted-foreground">
                                <EnvironmentName env={row.env} />
                              </span>
                            </span>
                          </MenuRadioItem>
                        ))}
                      </MenuRadioGroup>
                    </MenuPopup>
                  </Menu>
                )}
              </div>
            )
          ) : (
            <div className="flex items-center gap-3">
              <PackageArt id={review.req.id} />
              <div className="min-w-0 flex-1">
                <div className="font-semibold text-base select-text wrap-anywhere">
                  {review.req.manager === "mas" &&
                    current?.items.find((p) => p.id === review.req.id)
                      ?.name}{" "}
                  {review.req.id}
                </div>
                <div className="source-option flex items-center gap-2 text-caption text-muted-foreground">
                  <Mark name={review.req.manager} />
                  {review.req.manager}
                </div>
              </div>
            </div>
          )}
          {review ? (
            <>
              {review.req.manager === "mise" && !result && (
                <InstallVersion
                  req={review.req}
                  list={inventory[review.source.key]}
                  disabled={busy}
                  onSelect={(v) => preview(review.req.id, v)}
                />
              )}
              <div className="install-command">
                <div className="mb-1.5 flex items-center gap-2 font-medium text-muted-foreground">
                  <Terminal size={15} />
                  {t("安装命令")}
                </div>
                <code className="block select-text wrap-anywhere">
                  {review.plan.command}
                </code>
              </div>
              {!result && (
                <p className="text-sm text-muted-foreground">
                  {msg(review.plan.note)}
                </p>
              )}
            </>
          ) : (
            <>
              {source && !term && (
                <div className="space-y-3 pt-1">
                  <p className="text-caption text-muted-foreground">
                    {t("试试这些搜索")}
                  </p>
                  <div className="grid grid-cols-3 gap-2.5">
                    {suggestions(source.name).map((name) => (
                      <button
                        key={name}
                        className="install-choice"
                        title={name}
                        onClick={() => search(name)}
                      >
                        <PackageArt id={name} />
                        <span className="min-w-0 flex-1 truncate text-sm font-medium">
                          {name}
                        </span>
                        <ArrowUpRight
                          size={14}
                          className="text-muted-foreground"
                        />
                      </button>
                    ))}
                  </div>
                </div>
              )}
              {source && term && (
                <div
                  aria-live="polite"
                  className="text-sm text-muted-foreground"
                >
                  {!composing &&
                    (!current || current.error || !current.items.length ? (
                      <div className="flex min-h-28 items-center justify-center gap-2 text-center">
                        {!current ? (
                          <>
                            <LoaderCircle
                              className="animate-spin text-primary"
                              size={17}
                            />
                            {t("正在搜索…")}
                          </>
                        ) : current.error ? (
                          <>
                            <span role="alert">{msg(current.error)}</span>
                            <Button
                              variant="outline"
                              size="sm"
                              onClick={() => retry((n) => n + 1)}
                            >
                              {t("重试")}
                            </Button>
                          </>
                        ) : (
                          <>
                            <SearchX size={19} />
                            {t("没有匹配的软件包")}
                          </>
                        )}
                      </div>
                    ) : (
                      <div
                        key={token}
                        className="max-h-[min(45vh,22rem)] overflow-y-auto overscroll-contain"
                      >
                        <p className="mb-1 text-caption">
                          {t("匹配 {count} 项", {
                            count: current.items.length,
                          })}
                        </p>
                        <ul>
                          {current.items.map((p) => {
                            const exists = installed.has(p.id.toLowerCase());
                            const description =
                              multi && exists
                                ? t("已安装 · ") +
                                  inventory[key].items
                                    .filter(
                                      (item) =>
                                        item.id.toLowerCase() ===
                                        p.id.toLowerCase(),
                                    )
                                    .map((item) => item.version)
                                    .join(", ")
                                : source?.name === "mas"
                                  ? [p.description, p.id]
                                      .filter(Boolean)
                                      .join(" · ")
                                  : source?.name === "Homebrew"
                                    ? p.description
                                    : p.name !== p.id
                                      ? p.id
                                      : p.description;
                            return (
                              <li className="install-row" key={p.id}>
                                <PackageArt id={p.id} />
                                <div className="min-w-0 flex-1 select-text">
                                  <div
                                    className="truncate font-medium text-foreground"
                                    title={p.name}
                                  >
                                    {p.name}
                                  </div>
                                  {description && (
                                    <div
                                      className="truncate text-xs"
                                      title={description}
                                    >
                                      {description}
                                    </div>
                                  )}
                                </div>
                                {p.version && (
                                  <span
                                    className="max-w-28 truncate text-xs tabular-nums"
                                    title={p.version}
                                  >
                                    {p.version}
                                  </span>
                                )}
                                {exists && !multi ? (
                                  <span className="flex items-center gap-1 px-2 text-xs text-success-foreground">
                                    <CheckCircle2 size={14} />
                                    {t("已安装")}
                                  </span>
                                ) : (
                                  <Button
                                    size="sm"
                                    variant="outline"
                                    aria-label={
                                      multi
                                        ? t("为 {id} 选择版本", { id: p.id })
                                        : t("安装 {id}", { id: p.id })
                                    }
                                    disabled={busy}
                                    loading={pending === p.id}
                                    onClick={() => preview(p.id)}
                                  >
                                    {multi ? (
                                      t("选择版本")
                                    ) : (
                                      <>
                                        <Download />
                                        {t("安装")}
                                      </>
                                    )}
                                  </Button>
                                )}
                              </li>
                            );
                          })}
                        </ul>
                        {current.items.length >= 40 && (
                          <p className="pt-3 text-center text-xs">
                            {t("最多显示 {count} 项，请缩小搜索范围。", {
                              count: current.items.length,
                            })}
                          </p>
                        )}
                      </div>
                    ))}
                </div>
              )}
            </>
          )}
          {error && (
            <p
              role="alert"
              className="select-text text-sm wrap-anywhere text-destructive-foreground"
            >
              {msg(error)}
            </p>
          )}
          {result && (
            <div className="text-center">
              <StateArt kind="success" />
              <p
                role="status"
                className="select-text text-sm wrap-anywhere text-success-foreground"
              >
                {msg(result)}
              </p>
            </div>
          )}
        </DialogPanel>
        {review && (
          <DialogFooter>
            {!result && (
              <Button
                variant="ghost"
                disabled={busy}
                className="mr-auto"
                onClick={() => {
                  setReview(undefined);
                  setError("");
                  requestAnimationFrame(() => input.current?.focus());
                }}
              >
                <ArrowLeft />
                {t("返回")}
              </Button>
            )}
            <Button disabled={busy} variant="outline" onClick={onClose}>
              {result ? t("完成") : t("取消")}
            </Button>
            {!result && (
              <Button
                loading={running || !!pending}
                disabled={!!error}
                onClick={apply}
              >
                <Download />
                {t("确认安装")}
              </Button>
            )}
          </DialogFooter>
        )}
      </DialogPopup>
    </Dialog>
  );
}
