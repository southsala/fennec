import { PackageArt } from "@/components/shared/install-art";
import { useI18n, type Translator } from "@/i18n";
import { useState, type ReactNode } from "react";
import {
  BookOpen,
  ChevronRight,
  CodeXml,
  Cpu,
  Globe,
  HardDrive,
  PackageSearch,
  Scale,
  SlidersHorizontal,
  SquareTerminal,
  UserRound,
  type LucideIcon,
  Download,
  Info,
  Trash2,
  TriangleAlert,
} from "lucide-react";
import {
  CopyValue,
  PathField,
  VersionSummary,
} from "@/components/shared/detail-fields";
import { Badge } from "@/components/ui/badge";
import {
  Collapsible,
  CollapsibleTrigger,
  CollapsiblePanel,
} from "@/components/ui/collapsible";
import { Tooltip, TooltipTrigger, TooltipPopup } from "@/components/ui/tooltip";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Spinner } from "@/components/ui/spinner";
import { packageLicenseStatus } from "./license";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetPopup,
  SheetTitle,
  SheetDescription,
  SheetHeader,
  SheetPanel,
  SheetFooter,
} from "@/components/ui/sheet";
import { Mark, SystemMark, EnvironmentName } from "@/components/shared/marks";
import type { Row } from "@/features/managers/management";
import type { PackageEntry, PackageInfo } from "@/mygo";
import { PackageLinks, usePackageInfo } from "./package-info";

export type Item = PackageEntry & {
  source: Row;
  key: string;
  scope: string;
  warning: string;
};

export function location(row: Row) {
  return (row.env.wsl ? "WSL · " : "") + row.env.name;
}

export function displayCommand(p: Item, command: string) {
  return p.source.name === "pip" &&
    p.source.installs[0]?.arguments.includes("-m pip")
    ? "python -I -B -m " + command
    : command;
}

function ExpandableText({ value }: { value?: string }) {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  if (!value) return null;
  const long = value.length > 120;
  return (
    <span className="min-w-0 select-text wrap-anywhere">
      {long && !expanded ? value.slice(0, 120) + "…" : value}
      {long && (
        <Button
          variant="link"
          size="xs"
          className="ml-1 h-auto px-0 text-sm text-foreground underline"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? t("收起") : t("展开")}
        </Button>
      )}
    </span>
  );
}

function DetailRow({
  label,
  value,
  icon: Icon,
}: {
  label: string;
  value?: string;
  icon?: LucideIcon;
}) {
  return (
    <div>
      <dt>
        {Icon && <Icon className="size-4" />}
        {label}
      </dt>
      <dd>
        <ExpandableText value={value} />
      </dd>
    </div>
  );
}

export function LicenseBadge({
  item,
  info,
  compact = false,
}: {
  item: Item;
  info?: PackageInfo;
  compact?: boolean;
}) {
  const { t, msg } = useI18n();
  const source = item.licenseSource || info?.licenseSource;
  const status = packageLicenseStatus(
    item.license || info?.license,
    item.source.name,
    item.id,
    info?.publisher,
    info?.licenseURL,
  );
  if (!status) return null;
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Badge
            size="default"
            tabIndex={compact ? -1 : 0}
            className="cursor-help"
            variant={status.label === "开源" ? "success" : "secondary"}
          />
        }
        aria-label={msg(status.label) + t("，") + msg(status.reason)}
      >
        {msg(status.label)}
      </TooltipTrigger>
      <TooltipPopup className="max-w-72 leading-relaxed wrap-anywhere">
        <div className="font-medium">{item.license || info?.license}</div>
        {msg(status.reason)}
        {source && (
          <div className="text-muted-foreground">
            {t("依据为{source}。", { source: msg(source) })}
          </div>
        )}
      </TooltipPopup>
    </Tooltip>
  );
}

function Disclosure({
  title,
  icon: Icon,
  children,
}: {
  title: string;
  icon: LucideIcon;
  children: ReactNode;
}) {
  return (
    <Collapsible defaultOpen={false}>
      <CollapsibleTrigger
        render={<Button variant="ghost" />}
        className="h-9 w-full justify-start px-1 aria-expanded:[&>span:last-child]:rotate-90"
      >
        <Icon data-icon="inline-start" />
        {title}
        <span className="ml-auto text-muted-foreground transition-transform">
          <ChevronRight />
        </span>
      </CollapsibleTrigger>
      <CollapsiblePanel
        onTransitionEnd={(e) => {
          if (
            e.target === e.currentTarget &&
            e.propertyName === "height" &&
            e.currentTarget.offsetHeight > 0
          )
            e.currentTarget.parentElement?.scrollIntoView({ block: "nearest" });
        }}
      >
        <div className="pt-1">{children}</div>
      </CollapsiblePanel>
    </Collapsible>
  );
}

function facts(item: Item, info: PackageInfo | undefined, t: Translator) {
  const roles = [
    { label: t("发布者"), icon: UserRound, value: info?.publisher },
    { label: t("作者"), icon: UserRound, value: info?.author || item.author },
    { label: t("维护者"), icon: UserRound, value: info?.maintainer },
  ];
  const primary = roles.find((role) => role.value);
  const rows = [
    ...roles,
    { label: t("许可证"), icon: Scale, value: item.license || info?.license },
    { label: t("架构"), icon: Cpu, value: info?.architecture },
    { label: t("安装大小"), icon: HardDrive, value: info?.installedSize },
  ];
  return rows.map((row) => ({
    ...row,
    main: !!row.value && (!roles.includes(row) || primary === row),
  }));
}
function PackageFacts({
  item,
  info,
  advanced = false,
}: {
  item: Item;
  info?: PackageInfo;
  advanced?: boolean;
}) {
  const { t, msg } = useI18n();
  const rows = facts(item, info, t).filter(
    (row) => row.value?.trim() && row.main !== advanced,
  );
  const showID = !!item.id && (item.id === item.name) === advanced;
  if (!advanced && !showID && !rows.length) return null;
  const install =
    item.source.installs.find((i) => i.inPath) ?? item.source.installs[0];
  return (
    <section>
      {!advanced && (
        <h3 className="mb-1 text-sm font-semibold">{t("基本信息")}</h3>
      )}
      <dl className={advanced ? "package-source-info" : "package-facts"}>
        {showID && (
          <div className="col-span-full">
            <dt>
              {!advanced && <PackageSearch className="size-4" />}
              {t("包 ID")}
            </dt>
            <dd>
              <span className="min-w-0 wrap-anywhere">{item.id}</span>
              {item.id && <CopyValue label={t("包 ID")} value={item.id} />}
            </dd>
          </div>
        )}
        {advanced && (
          <>
            {(item.licenseSource || info?.licenseSource) && (
              <DetailRow
                label={t("许可依据")}
                value={msg(item.licenseSource || info?.licenseSource)}
              />
            )}
            {info?.dependencies && (
              <DetailRow label={t("依赖")} value={info.dependencies} />
            )}
            {install?.version && (
              <DetailRow label={t("管理器版本")} value={install.version} />
            )}
            {install?.path && (
              <div>
                <dt>{t("管理器路径")}</dt>
                <dd>
                  <span className="min-w-0 wrap-anywhere">{install.path}</span>
                  <CopyValue label={t("管理器路径")} value={install.path} />
                </dd>
              </div>
            )}
          </>
        )}
        {rows.map(({ label, value, icon }) => (
          <DetailRow
            key={label}
            icon={advanced ? undefined : icon}
            label={label}
            value={value}
          />
        ))}
      </dl>
    </section>
  );
}

function CommandLine({ value }: { value: string }) {
  return (
    <code className="min-w-0 select-text whitespace-pre-wrap wrap-anywhere">
      {value.split(/(\s+)/).map((part, i) => {
        if (i === 0) return <strong key={i}>{part}</strong>;
        if (part.startsWith("-")) return <span key={i}>{part}</span>;
        return part;
      })}
    </code>
  );
}

function ActionPreview({ item }: { item: Item }) {
  const { t, msg } = useI18n();
  const backup = item.source.name === "Go Modules" && item.remove;
  const actions = [
    [t("更新"), item.update || item.upgrade],
    [t("设为默认"), item.activate],
    [t("卸载"), backup ? "" : item.remove],
  ].filter(([, command]) => command);
  if (!actions.length && !backup) return null;
  return (
    <Disclosure title={t("管理命令")} icon={SquareTerminal}>
      {actions.length > 0 && (
        <dl className="package-terminal dark">
          {actions.map(([label, command]) => {
            const value = displayCommand(item, command);
            return (
              <div key={label} className="py-2.5">
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-3 leading-6">
                  <div className="flex min-w-0 gap-2">
                    <span
                      aria-hidden
                      className="select-none font-mono font-bold"
                    >
                      {item.source.env.name === "Windows" &&
                      !item.source.env.wsl
                        ? ">"
                        : "$"}
                    </span>
                    <CommandLine value={value} />
                  </div>
                  <CopyValue
                    label={t("{label}命令", { label })}
                    value={value}
                  />
                </dd>
              </div>
            );
          })}
        </dl>
      )}
      {backup && (
        <div className="mt-2 flex items-center gap-2 text-sm text-muted-foreground">
          <span className="min-w-0 select-text wrap-anywhere">
            {t("卸载时{backup}", { backup: msg(backup) })}
          </span>
          <CopyValue label={t("卸载说明")} value={msg(backup)} />
        </div>
      )}
    </Disclosure>
  );
}

export function PackageDetails({
  item: p,
  onClose,
  onReview,
}: {
  item?: Item;
  onClose: () => void;
  onReview: (
    action: "remove" | "update" | "upgrade" | "activate",
    item: Item,
  ) => void;
}) {
  const { t, msg } = useI18n();
  const { info, failed, loading, page } = usePackageInfo(p);
  const description =
    (p?.source.name === "rustup"
      ? msg(info?.description)
      : info?.description) || p?.description;
  const path = p?.location || info?.location;
  const homepage = info?.homepage || p?.homepage;
  const repo = info?.repository || p?.repository;
  const links = [
    {
      label: t("项目主页"),
      icon: Globe,
      short: homepage && homepage === repo ? t("主页与源码") : t("主页"),
      url: homepage,
    },
    {
      label: t("源码仓库"),
      icon: CodeXml,
      short: t("源码"),
      url: repo,
    },
    {
      label: t("官方文档"),
      icon: BookOpen,
      short: t("文档"),
      url: info?.documentation || p?.documentation,
    },
    {
      label: t("平台查询"),
      icon: PackageSearch,
      short: t("平台查询"),
      url: page,
    },
  ];
  return (
    <Sheet
      open={!!p}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <SheetPopup
        closeProps={{ "aria-label": t("关闭详情") }}
        className="package-details max-w-[32rem]"
      >
        {p && (
          <>
            <SheetHeader className="max-h-[35dvh] shrink-0 gap-1.5 overflow-y-auto pr-12">
              <div className="flex items-center gap-1">
                <PackageArt id={p.id || p.name} />
                <SheetTitle
                  title={p.name || p.id}
                  className="line-clamp-2 min-w-0 select-text text-2xl leading-tight wrap-anywhere"
                >
                  {p.name || p.id || t("未知软件包")}
                </SheetTitle>
                <LicenseBadge item={p} info={info} />
                {p.id && p.id === p.name && (
                  <CopyValue label={t("包 ID")} value={p.id} />
                )}
              </div>
              <SheetDescription className="flex flex-wrap items-center gap-1.5">
                <span className="sr-only">{t("软件包详情，包管理器")}</span>
                <Mark name={p.source.name} />
                {p.source.name}
                <span aria-hidden>·</span>
                <span className="sr-only">{t("运行环境")}</span>
                <SystemMark env={p.source.env} />
                <EnvironmentName env={p.source.env} />
                {p.scope && (
                  <>
                    <span aria-hidden>·</span>
                    <span className="wrap-anywhere">{msg(p.scope)}</span>
                  </>
                )}
              </SheetDescription>
            </SheetHeader>
            <SheetPanel key={p.key} className="flex flex-col gap-4 text-sm">
              {description && (
                <div className="leading-relaxed text-(--text) wrap-anywhere">
                  <ExpandableText value={description} />
                </div>
              )}
              <PackageLinks links={links} />
              <VersionSummary
                current={p.version}
                latest={p.latest}
                canUpdate={!!p.update}
                resolveOnUpdate={!!p.upgrade}
              />
              {(loading || failed) && (
                <p
                  role="status"
                  className="flex items-center gap-2 text-sm text-muted-foreground"
                >
                  {loading && <Spinner />}
                  {loading
                    ? t("正在读取…")
                    : info
                      ? t("刷新失败，正在显示上次的详情")
                      : t("部分信息读取失败，重新打开可重试")}
                </p>
              )}
              <PackageFacts item={p} info={info} />
              {path && <PathField envId={p.source.env.id} value={path} />}
              {p.reason && (
                <Alert variant="warning">
                  <TriangleAlert />
                  <AlertTitle>{t("操作受限")}</AlertTitle>
                  <AlertDescription className="select-text wrap-anywhere">
                    {msg(p.reason)}
                  </AlertDescription>
                </Alert>
              )}
              {p.warning && p.warning !== p.reason && (
                <Alert>
                  <Info />
                  <AlertTitle>{t("来源提示")}</AlertTitle>
                  <AlertDescription className="select-text wrap-anywhere">
                    {msg(p.warning)}
                  </AlertDescription>
                </Alert>
              )}
              <div className="flex flex-col gap-2 [&>:not(:last-child)]:mt-2">
                <ActionPreview item={p} />
                <Disclosure title={t("高级")} icon={SlidersHorizontal}>
                  <PackageFacts item={p} info={info} advanced />
                  <PackageLinks
                    addresses
                    links={
                      info?.licenseURL
                        ? [
                            ...links,
                            {
                              label: t("许可原文"),
                              icon: Scale,
                              short: t("许可原文"),
                              url: info.licenseURL,
                            },
                          ]
                        : links
                    }
                  />
                </Disclosure>
              </div>
            </SheetPanel>
            <SheetFooter className="flex-row flex-wrap items-center">
              <Button
                className="mr-auto"
                variant="destructive-outline"
                disabled={!p.remove}
                onClick={() => onReview("remove", p)}
              >
                <Trash2 />
                {t("卸载")}
              </Button>
              {p.activate && (
                <Button
                  variant="outline"
                  onClick={() => onReview("activate", p)}
                >
                  {t("设为默认")}
                </Button>
              )}
              <Button
                className="min-w-0 max-w-[45%]"
                disabled={!p.update && !p.upgrade}
                onClick={() => onReview(p.update ? "update" : "upgrade", p)}
              >
                <Download />
                <span className="truncate">
                  {p.update && p.latest
                    ? t("更新至 {version}", { version: p.latest })
                    : t("更新")}
                </span>
              </Button>
            </SheetFooter>
          </>
        )}
      </SheetPopup>
    </Sheet>
  );
}
