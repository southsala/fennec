import { LanguageContext, useLanguage } from "@/i18n";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  Boxes,
  PanelLeftClose,
  RefreshCw,
  Settings,
  SlidersHorizontal,
  Search,
  TriangleAlert,
  X,
} from "lucide-react";
import { isMyGo } from "mygo-runtime";
import { macOS, windows } from "@/lib/foreground";
import { Desktop, type UpdateInfo } from "./mygo";
import { useUpdateChecks } from "@/features/updates/use-update-checks";
import { UpdatePanel, UpdateSummary } from "@/features/updates/update-panel";
import { availableUpdates } from "@/features/updates/updates";
import { useScanner } from "@/hooks/use-scanner";
import {
  PackageNavigation,
  EnvironmentPicker,
  type Page,
} from "@/components/shared/sidebar";
import { SettingsPage } from "@/features/settings/settings";
import { AboutFennec } from "@/features/settings/about-fennec";
import { useDesktop } from "@/hooks/use-desktop";
import {
  preferencesKey,
  readPreferences,
  type Preferences,
} from "@/features/settings/preferences";
import { usePackages } from "@/features/packages/use-packages";
import { PackagesPage } from "@/features/packages/packages-page";
import { Mark } from "@/components/shared/marks";
import { ManagerList, ProblemSummary } from "@/features/managers/manager-list";
import { BatchManagement } from "@/features/managers/batch-management";
import {
  listScope,
  packageScope,
  readHidden,
  readManaged,
  readPackageOrder,
  savePackageOrder,
  setHidden as saveHidden,
  setManaged,
  sortPackages,
  type Row,
} from "@/features/managers/management";
import { Button } from "@/components/ui/button";
import { Dialog, DialogCreateHandle, DialogPopup } from "@/components/ui/dialog";
import { Alert, AlertDescription } from "@/components/ui/alert";
import {
  Empty,
  EmptyHeader,
  EmptyTitle,
  EmptyDescription,
} from "@/components/ui/empty";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Sheet, SheetPopup } from "@/components/ui/sheet";
import { StateArt } from "@/components/shared/visuals";
import logo from "@/assets/fox.svg";
import landscape from "@/assets/desert.svg";

export function App() {
  const [about] = useState(() => DialogCreateHandle());
  const [note, setNote] = useState("");
  const [prefs, setPrefs] = useState(() => readPreferences(localStorage));
  const i18n = useLanguage(prefs.language);
  const { t, msg } = i18n;
  const [page, setPage] = useState<Page>("packages");
  const showSettings = page === "settings";
  const showPackages = page === "packages";
  const [viewKey, setViewKey] = useState(0);
  const [searchOpen, setSearchOpen] = useState(false);
  const [refreshTarget, setRefreshTarget] = useState<HTMLDivElement | null>(
    null,
  );
  const [packageManager, setPackageManager] = useState("");
  function change(patch: Partial<Preferences>) {
    const next = { ...prefs, ...patch };
    try {
      localStorage.setItem(preferencesKey, JSON.stringify(next));
    } catch {
      setNote(t("设置保存失败，请检查本地存储后重试"));
      return;
    }
    if (next.includeWSL !== prefs.includeWSL) {
      clearEnvironment();
    }
    setPrefs(next);
  }
  const includeWSL = windows && prefs.includeWSL;
  const [expanded, setExpanded] = useState<boolean | null>(null);
  const [query, setQuery] = useState("");
  const [panel, setPanel] = useState<"manage" | "updates" | null>(null);
  const [detailKey, setDetailKey] = useState<string | null>(null);
  const [selected, setSelected] = useState(() => readManaged(localStorage));
  const [hidden, setHidden] = useState(() => readHidden(localStorage));
  const [batch, setBatch] = useState<UpdateInfo[]>([]);
  const [updating, setUpdating] = useState(false);
  const {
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
    waitForRescan,
    refresh,
  } = useScanner(includeWSL, selected, updating, t, setNote);
  const { checks } = useUpdateChecks(
    rechecking ? undefined : snapshot,
    selected,
    updating,
  );
  function reviewUpdates(items: UpdateInfo[]) {
    setBatch(items);
    setPanel("updates");
  }
  const [manualOrder, setManualOrder] = useState(() =>
    readPackageOrder(localStorage),
  );
  const search = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);

  function manage(key: string | string[], enabled: boolean) {
    try {
      setSelected(setManaged(localStorage, selected, key, enabled));
      if (showAvailable || (!enabled && managedCount === 1)) setExpanded(true);
    } catch {
      setNote(t("接入状态保存失败，请检查本地存储后重试"));
    }
  }

  function reset() {
    setDetailKey(null);
    setExpanded(null);
    setQuery("");
    setSearchOpen(false);
  }
  function switchPage(next: Page, manager = "") {
    setPage(next);
    setPackageManager(manager);
    setViewKey((key) => key + 1);
    reset();
  }
  function navigate(id: string) {
    setEnv(id);
    reset();
  }
  useEffect(() => {
    function keyboard(e: KeyboardEvent) {
      if ((macOS ? e.metaKey : e.ctrlKey) && e.key.toLowerCase() === "f") {
        e.preventDefault();
        const dialog = document.querySelector('[role="dialog"]');
        const input = dialog ? dialog.querySelector("input") : search.current;
        if (!dialog && !showSettings) setSearchOpen(true);
        input?.focus();
        input?.select();
      }
    }
    window.addEventListener("keydown", keyboard);
    return () => {
      window.removeEventListener("keydown", keyboard);
    };
  }, [showSettings]);
  useLayoutEffect(() => {
    const system = window.matchMedia("(prefers-color-scheme: dark)");
    function apply() {
      const dark =
        prefs.theme === "system" ? system.matches : prefs.theme === "dark";
      document.documentElement.classList.toggle("dark", dark);
      if (isMyGo())
        void Desktop.windowStyle(dark, false).catch(() =>
          setNote(t("窗口设置应用失败")),
        );
    }
    apply();
    if (prefs.theme === "system") {
      system.addEventListener("change", apply);
      return () => system.removeEventListener("change", apply);
    }
  }, [prefs.theme]);
  const {
    all,
    candidates,
    packages,
    hiddenPackages,
    listed,
    problems,
    managedCount,
    needsSetup,
  } = listScope(results, selected, env, hidden, query, msg);
  // Wait for discovery before deciding whether this environment needs setup.
  useLayoutEffect(() => {
    if (!initial && showPackages && managedCount === 0) switchPage("managers");
  }, [initial, showPackages, managedCount]);
  const currentEnv = envs.find((e) => e.id === env);
  const packageRows = sortPackages(
    listed.filter(
      (row) => row.supportsPackages && (!env || row.env.id === env),
    ),
    "default",
    manualOrder,
  );
  const inventory = usePackages(
    listed.filter((row) => row.supportsPackages),
    !updating,
    snapshot,
  );
  const desktop = useDesktop({
    selected,
    rows: listed,
    data: inventory.data,
    english: i18n.locale === "en",
    busy: updating,
    failed: () => setNote(t("运行设置保存失败，请重试")),
    action: (name) => {
      if (name === "rescan") {
        void refresh();
        return;
      }
      setPanel(null);
      if (name === "settings") switchPage("settings");
      else {
        setEnv("");
        switchPage("packages");
        if (name === "refresh") void refresh();
      }
    },
  });
  const manager = packageRows.some((row) => row.name === packageManager)
    ? packageManager
    : "";
  useEffect(() => {
    if (!initial && !manager) setPackageManager("");
  }, [initial, manager]);
  useEffect(() => {
    list.current?.scrollTo(0, 0);
  }, [env, query, needsSetup]);
  useEffect(() => {
    if (!note) return;
    const timer = setTimeout(() => setNote(""), 3000);
    return () => clearTimeout(timer);
  }, [note]);
  function showProblem(key: string) {
    if (hidden.has(key)) setExpanded(true);
    setDetailKey(key);
    requestAnimationFrame(() =>
      document
        .getElementById("manager-" + encodeURIComponent(key))
        ?.scrollIntoView({ block: "nearest" }),
    );
  }
  const scope = packageScope(packageRows, manager, inventory.data);
  const environmentPicker = envs.length > 1 && (
    <EnvironmentPicker
      envs={envs}
      results={results}
      current={currentEnv}
      listed={listed}
      data={inventory.data}
      onChange={navigate}
    />
  );
  const titles: Record<Page, string> = {
    packages: manager || t("全部软件包"),
    managers: t("包管理器"),
    settings: t("设置"),
  };
  const noResults = !candidates.length;
  const hasMatches = packages.length > 0 || hiddenPackages.length > 0;
  const showAvailable =
    !packages.some((row) => row.managed) || (expanded ?? !!query.trim());
  function showPackage(row: Row) {
    try {
      setHidden(saveHidden(localStorage, hidden, [row.key], false));
      if (!row.managed) setExpanded(true);
      setNote(
        t("已显示 {name} · {env}", { name: row.name, env: row.env.name }),
      );
    } catch {
      setNote(t("未能保存显示设置，请重试。"));
    }
  }
  function reorder(keys: string[]) {
    try {
      setManualOrder(savePackageOrder(localStorage, manualOrder, all, keys));
    } catch {
      setNote(t("顺序保存失败，请检查本地存储后重试"));
    }
  }
  const errors = results.filter((r) => r.error && (!env || r.env.id === env));
  const scanError = noResults && !!(errors.length || warning);
  const openManagement = () => setPanel("manage");
  return (
    <LanguageContext value={i18n}>
      <div className="app" data-collapsed={prefs.collapsed}>
        <aside>
          <div className="brand">
            {!prefs.collapsed && (
              <>
                <img src={logo} alt="" />
                Fennec
              </>
            )}
            <Button
              size="icon"
              variant="ghost"
              title={prefs.collapsed ? t("展开侧边栏") : t("收起侧边栏")}
              aria-label={prefs.collapsed ? t("展开侧边栏") : t("收起侧边栏")}
              aria-expanded={!prefs.collapsed}
              onClick={() => change({ collapsed: !prefs.collapsed })}
            >
              {prefs.collapsed ? (
                <img src={logo} alt="" className="shrink-0" draggable={false} />
              ) : (
                <PanelLeftClose />
              )}
            </Button>
          </div>
          <PackageNavigation
            collapsed={prefs.collapsed}
            page={page}
            manager={manager}
            scope={scope}
            loading={initial || inventory.pending}
            onNavigate={switchPage}
          />
          <div className="bottom">
            <img className="desert" alt="" src={landscape} draggable={false} />
          </div>
        </aside>
        <main className="packages">
          <header className="titlebar">
            {!showSettings && environmentPicker}
            <h1 className="flex items-center gap-2">
              {showPackages &&
                (manager ? (
                  <Mark name={manager} />
                ) : (
                  <Boxes size={20} strokeWidth={1.8} aria-hidden="true" />
                ))}
              <span className="truncate">{titles[page]}</span>
            </h1>
            <div
              className="tools"
              onBlur={(e) => {
                if (!query && !e.currentTarget.contains(e.relatedTarget))
                  setSearchOpen(false);
              }}
            >
              <div className="refresh-slot" ref={setRefreshTarget}>
                {!showSettings && !showPackages && (
                  <Button
                    variant="ghost"
                    size="icon"
                    title={t("重新扫描")}
                    aria-label={t("重新扫描")}
                    disabled={refreshing || updating || initial}
                    onClick={rescan}
                  >
                    <RefreshCw className={refreshing ? "animate-spin" : ""} />
                  </Button>
                )}
              </div>
              <Button
                size="icon"
                variant="ghost"
                title={t("管理包管理器")}
                aria-label={t("管理包管理器")}
                aria-current={page === "managers" ? "page" : undefined}
                onClick={() => switchPage("managers")}
              >
                <SlidersHorizontal />
              </Button>
              <Button
                size="icon"
                variant="ghost"
                title={t("设置")}
                aria-label={t("设置")}
                aria-current={showSettings ? "page" : undefined}
                onClick={() => switchPage("settings")}
              >
                <Settings />
              </Button>
              {!showSettings && searchOpen && (
                <InputGroup className="max-w-[290px]">
                  <InputGroupAddon>
                    <Search />
                  </InputGroupAddon>
                  <InputGroupInput
                    autoFocus
                    ref={search}
                    aria-label={
                      showPackages ? t("搜索软件包") : t("搜索包管理器")
                    }
                    placeholder={
                      showPackages
                        ? t("搜索软件包、ID 或来源…")
                        : t("搜索名称、版本或路径…")
                    }
                    value={query}
                    onChange={(e) => {
                      setQuery(e.target.value);
                      setExpanded(null);
                    }}
                    onKeyDown={(e) => {
                      if (e.key === "Escape") {
                        setQuery("");
                        setSearchOpen(false);
                      }
                    }}
                  />
                  <InputGroupAddon align="inline-end">
                    {query ? (
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={t("清除搜索")}
                        onClick={() => {
                          setQuery("");
                          search.current?.focus();
                        }}
                      >
                        <X />
                      </Button>
                    ) : (
                      <kbd>{macOS ? "⌘ F" : "Ctrl F"}</kbd>
                    )}
                  </InputGroupAddon>
                </InputGroup>
              )}
            </div>
          </header>
          <AboutFennec
            handle={about}
            automatic={prefs.checkAppUpdates}
            onAutomaticChange={(checkAppUpdates) => change({ checkAppUpdates })}
          />
          {note && !panel && (
            <div role="status" className="notice">
              {note}
            </div>
          )}
          {!showSettings && (warning || errors.length > 0) && (
            <Alert variant="warning" className="max-h-24 overflow-auto">
              <TriangleAlert />
              <AlertDescription>
                {msg(warning)}
                {errors.map((r) => (
                  <p key={r.env.id}>
                    {r.env.name} · {msg(r.error)}
                  </p>
                ))}
              </AlertDescription>
            </Alert>
          )}
          {showSettings ? (
            <SettingsPage
              about={about}
              desktop={desktop}
              prefs={prefs}
              change={change}
              windows={windows}
              tools={tools}
              rows={all}
            />
          ) : initial || (showPackages && !managedCount) ? (
            <Empty role="status">
              <StateArt kind="scan" />
              <EmptyTitle>{t("正在扫描环境…")}</EmptyTitle>
            </Empty>
          ) : showPackages ? (
            <PackagesPage
              refreshTarget={refreshTarget}
              key={JSON.stringify([env, viewKey])}
              inventory={inventory}
              scope={scope}
              manager={manager}
              query={query}
              onManage={() => switchPage("managers")}
              onReset={reset}
              onRunning={setUpdating}
            />
          ) : (
            <div className="package-scroll" ref={list}>
              <ProblemSummary
                rows={problems}
                hidden={hidden}
                onDetails={showProblem}
              />
              <UpdateSummary
                items={availableUpdates(packages, checks)}
                onUpdate={reviewUpdates}
              />
              {hasMatches && (
                <ManagerList
                  key={env}
                  checks={checks}
                  onUpdate={reviewUpdates}
                  checking={checking}
                  onRecheck={recheck}
                  rows={sortPackages(packages, "default", manualOrder)}
                  hiddenRows={sortPackages(
                    hiddenPackages,
                    "default",
                    manualOrder,
                  )}
                  onShow={showPackage}
                  onReorder={reorder}
                  needsSetup={needsSetup}
                  expanded={showAvailable}
                  onExpand={setExpanded}
                  onManage={manage}
                  detailKey={detailKey}
                  onDetails={(key) =>
                    setDetailKey((current) => (current === key ? null : key))
                  }
                  onSettings={openManagement}
                />
              )}
              {!hasMatches && (
                <Empty>
                  <EmptyHeader>
                    <StateArt
                      kind={
                        scanError ? "offline" : noResults ? "setup" : "search"
                      }
                    />
                    <EmptyTitle>
                      {scanError
                        ? t("无法完成环境扫描")
                        : noResults
                          ? t("当前环境没有检测结果")
                          : t("没有匹配的包管理器")}
                    </EmptyTitle>
                    <EmptyDescription>
                      {scanError
                        ? t("检查环境是否可用，然后重新扫描。")
                        : noResults
                          ? t("可在设置中查看支持的包管理工具。")
                          : t("尝试其他关键词或清除搜索。")}
                    </EmptyDescription>
                  </EmptyHeader>
                  {noResults && (
                    <div className="flex gap-2">
                      {scanError && (
                        <Button
                          disabled={refreshing || updating}
                          onClick={rescan}
                        >
                          <RefreshCw
                            className={refreshing ? "animate-spin" : ""}
                          />
                          {t("重试")}
                        </Button>
                      )}
                      <Button
                        variant="outline"
                        onClick={() => switchPage("settings")}
                      >
                        {t("设置")}
                      </Button>
                    </div>
                  )}
                  {query && (
                    <Button size="sm" variant="outline" onClick={reset}>
                      {t("清除搜索")}
                    </Button>
                  )}
                </Empty>
              )}
            </div>
          )}
        </main>
        <Dialog
          open={panel === "manage"}
          onOpenChange={(open) => {
            if (!open) setPanel(null);
          }}
        >
          <DialogPopup
            className="batch-management h-[min(48rem,90dvh)] max-w-2xl"
            showCloseButton={false}
            bottomStickOnMobile={false}
          >
            <BatchManagement
              rows={sortPackages(candidates, "default", manualOrder)}
              hidden={hidden}
              onHidden={setHidden}
            />
          </DialogPopup>
        </Dialog>
        <Sheet
          open={panel === "updates"}
          onOpenChange={(open) => {
            if (!open && !updating) {
              setPanel(null);
            }
          }}
        >
          <SheetPopup
            showCloseButton={!updating}
            closeProps={{ "aria-label": t("关闭") }}
          >
            {panel === "updates" && (
              <UpdatePanel
                items={batch}
                running={updating}
                onRunning={(running) => {
                  setUpdating(running);
                  if (!running) waitForRescan();
                }}
              />
            )}
          </SheetPopup>
        </Sheet>
      </div>
    </LanguageContext>
  );
}
