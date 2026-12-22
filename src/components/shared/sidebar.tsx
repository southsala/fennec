import { useI18n } from "@/i18n";
import { useLayoutEffect, useRef } from "react";
import { Layers, Boxes, ArrowUp, Terminal, TriangleAlert } from "lucide-react";
import {
  Menu,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
  MenuTrigger,
} from "@/components/ui/menu";
import { Mark, SystemMark, WslBadge } from "./marks";
import type { PackageList, Environment, Result } from "@/mygo";
import { packageScope, type Row } from "@/features/managers/management";

function environmentName(env: Environment) {
  return env.wsl ? "WSL · " + env.name : env.name;
}

function EnvironmentLabel({ env }: { env?: Environment }) {
  const { t } = useI18n();
  return (
    <>
      {env ? (
        <SystemMark env={env} fallback={<Terminal className="size-4.5" />} />
      ) : (
        <Layers className="size-4.5" />
      )}
      <span className="truncate">{env?.name ?? t("全部环境")}</span>
      {env?.wsl && <WslBadge />}
    </>
  );
}

export function EnvironmentPicker({
  envs,
  results,
  current,
  listed,
  data,
  onChange,
}: {
  envs: Environment[];
  results: Result[];
  current?: Environment;
  listed: Row[];
  data: Record<string, PackageList>;
  onChange: (id: string) => void;
}) {
  const { t } = useI18n();
  const label =
    t("运行环境") +
    " · " +
    (current ? environmentName(current) : t("全部环境"));
  return (
    <Menu>
      <MenuTrigger
        className="environment-picker"
        title={label}
        aria-label={label}
      >
        {current ? (
          <SystemMark
            env={current}
            fallback={<Terminal className="size-4.5" />}
          />
        ) : (
          <Layers className="size-4.5" />
        )}
      </MenuTrigger>
      <MenuPopup
        align="start"
        sideOffset={6}
        className="w-72"
        aria-label={t("运行环境")}
      >
        <MenuRadioGroup value={current?.id ?? ""} onValueChange={onChange}>
          {[undefined, ...envs].map((env) => {
            const id = env?.id ?? "";
            const error = env && results.find((r) => r.env.id === id)?.error;
            const rows = env
              ? listed.filter((row) => row.env.id === id)
              : listed;
            const scope = packageScope(
              rows.filter((row) => row.supportsPackages),
              "",
              data,
            );
            const incomplete = scope.active.some(
              (r) => !data[r.key] || data[r.key].failed,
            );
            return (
              <MenuRadioItem
                key={id}
                value={id}
                closeOnClick
                aria-label={env ? environmentName(env) : t("全部环境")}
                className="sm:min-h-14 grid-cols-[.75rem_minmax(0,1fr)] pr-2"
              >
                <span
                  className="flex min-w-0 flex-wrap items-center gap-2"
                  title={env ? environmentName(env) : t("全部环境")}
                >
                  <EnvironmentLabel env={env} />
                  {error ? (
                    <TriangleAlert
                      className="ml-auto size-4 text-warning-foreground"
                      aria-label={t("检测失败")}
                    />
                  ) : (
                    <span className="basis-full pl-[26px] text-xs text-muted-foreground tabular-nums">
                      {t("已接入 {count}", { count: rows.length })} ·{" "}
                      {incomplete
                        ? "…"
                        : t("{count} 个软件包", { count: scope.total })}
                    </span>
                  )}
                </span>
              </MenuRadioItem>
            );
          })}
        </MenuRadioGroup>
      </MenuPopup>
    </Menu>
  );
}

export type Page = "packages" | "managers" | "settings";

function UpdateCount({ count }: { count: number }) {
  const { t } = useI18n();
  if (!count) return null;
  return (
    <span
      className="update-count"
      title={t("{count} 个软件包可更新", { count })}
    >
      <ArrowUp aria-hidden="true" />
      {count}
    </span>
  );
}

export function PackageNavigation({
  collapsed,
  page,
  manager,
  scope,
  loading,
  onNavigate,
}: {
  collapsed: boolean;
  page: Page;
  manager: string;
  scope: ReturnType<typeof packageScope>;
  loading: boolean;
  onNavigate: (page: Page, manager?: string) => void;
}) {
  const { t } = useI18n();
  const active = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    if (active.current) active.current.scrollIntoView({ block: "nearest" });
    else if (page === "packages") list.current?.scrollTo(0, 0);
  }, [page, manager]);
  const counted = !scope.managers.some((group) => group.pending);
  const total =
    counted && (scope.managers.length > 0 || !loading)
      ? scope.total
      : loading
        ? "…"
        : null;
  return (
    <>
      <nav
        className="package-overview package-nav-row"
        aria-label={t("主导航")}
      >
        <button
          className="all-packages"
          title={
            total == null ? t("全部软件包") : t("全部软件包") + " · " + total
          }
          aria-label={t("全部软件包")}
          aria-description={
            counted
              ? t("共 {total} 个软件包，{count} 个可更新", {
                  total: scope.total,
                  count: scope.updateCount,
                })
              : undefined
          }
          aria-current={page === "packages" && !manager ? "page" : undefined}
          onClick={() => onNavigate("packages")}
        >
          <Boxes />
          <span className="truncate">{t("全部软件包")}</span>
        </button>
        {counted && <UpdateCount count={scope.updateCount} />}
        <small>{total}</small>
      </nav>
      <nav ref={list} className="manager-filters" aria-label={t("包管理器")}>
        {scope.managers.map((group) => {
          const hasWSL = group.environments.some((env) => env.wsl);
          const origins = hasWSL
            ? group.environments.map(environmentName).join(t("、"))
            : "";
          const current = page === "packages" && manager === group.name;
          return (
            <div className="package-nav-row" key={group.name}>
              <button
                ref={current ? active : undefined}
                title={origins ? group.name + " · " + origins : group.name}
                aria-label={group.name}
                aria-description={
                  group.pending
                    ? undefined
                    : t("{count} 个软件包可更新", { count: group.updateCount })
                }
                aria-current={current ? "page" : undefined}
                onClick={() => onNavigate("packages", group.name)}
              >
                <Mark name={group.name} />
                <span className="truncate">{group.name}</span>
                {hasWSL && <WslBadge compact={collapsed} />}
              </button>
              {!group.pending && <UpdateCount count={group.updateCount} />}
              <small>
                {group.pending
                  ? loading
                    ? "…"
                    : null
                  : group.failed
                    ? "!"
                    : group.count}
              </small>
            </div>
          );
        })}
      </nav>
    </>
  );
}
