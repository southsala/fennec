import { useI18n } from "@/i18n";
import { useRef, type ReactNode } from "react";
import {
  DndContext,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import {
  restrictToParentElement,
  restrictToVerticalAxis,
} from "@dnd-kit/modifiers";
import {
  SortableContext,
  arrayMove,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import {
  ChevronDown,
  ChevronRight,
  ChevronUp,
  Download,
  Eye,
  GripVertical,
  ListChecks,
  CheckCheck,
  RefreshCw,
  TriangleAlert,
} from "lucide-react";
import { Banner } from "@/components/shared/visuals";
import { Button } from "@/components/ui/button";
import {
  Menu,
  MenuGroup,
  MenuItem,
  MenuPopup,
  MenuTrigger,
} from "@/components/ui/menu";
import {
  Collapsible,
  CollapsiblePanel,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Details, InstallChannel, ManagementSwitch } from "./details";
import { EnvironmentName, Mark, SystemMark } from "@/components/shared/marks";
import { diagnosis, type Row } from "./management";
import type { UpdateInfo } from "@/mygo";
import { currentCheck, type UpdateCheck } from "@/features/updates/updates";

type ListProps = {
  rows: Row[];
  hiddenRows: Row[];
  onShow: (row: Row) => void;
  checks: Map<string, UpdateCheck>;
  onUpdate: (items: UpdateInfo[]) => void;
  onReorder: (keys: string[]) => void;
  needsSetup: boolean;
  expanded: boolean;
  onExpand: (open: boolean) => void;
  onManage: (key: string | string[], enabled: boolean) => void;
  detailKey: string | null;
  onDetails: (key: string) => void;
  onSettings: () => void;
  checking: string | null;
  onRecheck: (row: Row) => void;
};

function rowTitle(row: Row) {
  return row.env.wsl ? `${row.name} · WSL ${row.env.name}` : row.name;
}

export function ProblemSummary({
  rows,
  hidden,
  onDetails,
}: Pick<ListProps, "rows" | "onDetails"> & { hidden: ReadonlySet<string> }) {
  const { t, msg } = useI18n();
  if (!rows.length) return null;
  const name = (row: Row) =>
    rowTitle(row) + (hidden.has(row.key) ? t("（已隐藏）") : "");
  const names = rows.map(name).join(t("、"));
  const button = <Button variant="outline" size="sm" />;
  return (
    <div className="update-summary">
      <div className="flex min-w-0 items-center gap-2">
        <TriangleAlert
          aria-hidden="true"
          className="size-4 text-warning-foreground"
        />
        <span className="truncate" title={names} role="status">
          {t("{count} 个包管理器需要注意，{names}", {
            count: rows.length,
            names,
          })}
        </span>
      </div>
      {rows.length === 1 ? (
        <Button
          variant="outline"
          size="sm"
          onClick={() => onDetails(rows[0].key)}
        >
          {t("查看问题")} <ChevronRight data-icon="inline-end" />
        </Button>
      ) : (
        <Menu>
          <MenuTrigger render={button}>
            {t("查看问题")} <ChevronDown data-icon="inline-end" />
          </MenuTrigger>
          <MenuPopup align="end">
            <MenuGroup>
              {rows.map((row) => (
                <MenuItem key={row.key} onClick={() => onDetails(row.key)}>
                  <Mark name={row.name} />
                  <span className="flex max-w-80 flex-col">
                    <span className="truncate">{name(row)}</span>
                    <span className="text-sm text-muted-foreground">
                      {msg(diagnosis(row)?.reason)}
                    </span>
                  </span>
                </MenuItem>
              ))}
            </MenuGroup>
          </MenuPopup>
        </Menu>
      )}
    </div>
  );
}

function SortableRow({
  row,
  children,
  move,
}: {
  row: Row;
  children: ReactNode;
  move: (from: number, to: number) => void;
}) {
  const { t } = useI18n();
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
    index,
    items,
  } = useSortable({ id: row.key });
  return (
    <li
      ref={setNodeRef}
      className="package-row"
      data-state={row.managed ? "managed" : "unmanaged"}
      data-dragging={isDragging || undefined}
      style={{ transform: CSS.Translate.toString(transform), transition }}
    >
      <button
        ref={setActivatorNodeRef}
        className="package-grip"
        {...attributes}
        {...listeners}
        onPointerDownCapture={(event) => {
          if (event.isPrimary && event.button === 0)
            event.currentTarget.setPointerCapture(event.pointerId);
        }}
        onKeyDown={(event) => {
          if (
            isDragging ||
            (event.key !== "ArrowUp" && event.key !== "ArrowDown")
          )
            return;
          event.preventDefault();
          const handle = event.currentTarget;
          move(index, index + (event.key === "ArrowUp" ? -1 : 1));
          requestAnimationFrame(() =>
            handle.scrollIntoView({ block: "nearest" }),
          );
        }}
        disabled={items.length < 2}
        aria-label={t("调整 {env} 的 {name} 顺序，第 {index} 项", {
          env: row.env.name,
          name: row.name,
          index: index + 1,
        })}
        aria-keyshortcuts="ArrowUp ArrowDown"
        aria-roledescription={t("排序手柄")}
        title={items.length < 2 ? t("组内只有一项") : t("拖动调整顺序")}
      >
        <GripVertical size={16} />
      </button>
      {children}
    </li>
  );
}

function SortableGroup({
  rows,
  onReorder,
  children,
}: Pick<ListProps, "rows" | "onReorder"> & {
  children: (row: Row) => ReactNode;
}) {
  const { t } = useI18n();
  const sensors = useSensors(useSensor(PointerSensor));
  const keys = rows.map((row) => row.key);
  const centerOffset = useRef(0);
  const release = useRef<number | null>(null);
  function move(from: number, to: number) {
    if (from >= 0 && to >= 0 && to < keys.length && from !== to)
      onReorder(arrayMove(keys, from, to));
  }
  return (
    <DndContext
      sensors={sensors}
      collisionDetection={closestCenter}
      modifiers={[restrictToVerticalAxis, restrictToParentElement]}
      accessibility={{
        screenReaderInstructions: {
          draggable: t("按上下方向键调整顺序。"),
        },
        announcements: {
          onDragStart: () => t("开始调整顺序"),
          onDragOver: ({ over }) =>
            over
              ? t("第 {index} 项，共 {total} 项", {
                  index: keys.indexOf(String(over.id)) + 1,
                  total: keys.length,
                })
              : undefined,
          onDragEnd: () => t("调整结束"),
          onDragCancel: () => t("已取消调整"),
        },
      }}
      onDragStart={({ activatorEvent }) => {
        release.current = null;
        if (
          activatorEvent instanceof PointerEvent &&
          activatorEvent.target instanceof Element
        ) {
          const rect = activatorEvent.target
            .closest("li")
            ?.getBoundingClientRect();
          centerOffset.current = rect
            ? rect.top + rect.height / 2 - activatorEvent.clientY
            : 0;
        }
      }}
      onDragEnd={({ active, over }) => {
        const from = keys.indexOf(String(active.id));
        const to = release.current ?? keys.indexOf(String(over?.id));
        move(from, to);
      }}
    >
      <SortableContext items={keys} strategy={verticalListSortingStrategy}>
        <ul
          aria-label={rows[0].managed ? t("已接入") : t("未设置")}
          onPointerUpCapture={(event) => {
            // A quick drop can precede the next collision-detection frame.
            const list = event.currentTarget;
            if (!event.isPrimary) return;
            const y =
              event.clientY +
              centerOffset.current -
              list.getBoundingClientRect().top;
            const index = Array.from(list.children).findIndex(
              (item) =>
                item instanceof HTMLElement &&
                y < item.offsetTop + item.offsetHeight,
            );
            release.current = index < 0 ? keys.length - 1 : index;
          }}
        >
          {rows.map((row) => (
            <SortableRow key={row.key} row={row} move={move}>
              {children(row)}
            </SortableRow>
          ))}
        </ul>
      </SortableContext>
    </DndContext>
  );
}

export function ManagerList({
  rows,
  checking,
  onRecheck,
  hiddenRows,
  onShow,
  checks,
  onUpdate,
  onReorder,
  needsSetup,
  expanded,
  onExpand,
  onManage,
  onDetails,
  detailKey,
  onSettings,
}: ListProps) {
  const { t, msg } = useI18n();
  const managed = rows.filter((row) => row.managed);
  const available = rows.filter((row) => !row.managed);
  const hasMore = available.length > 0 || hiddenRows.length > 0;
  const expandLabel = available.length
    ? t("显示其余 {count} 个", { count: available.length })
    : t("查看已隐藏项");

  function renderRow(row: Row, isHidden = false) {
    const { name, env, installs, key, status } = row;
    const first = installs.find((item) => item.inPath) ?? installs[0];
    const offer = currentCheck(row, checks)?.offer;
    const title = rowTitle(row);
    const issue = diagnosis(row);
    const retry = issue?.retry;
    const open = detailKey === key;
    const detailId = "manager-" + encodeURIComponent(key);
    return (
      <>
        <div className="package-identity">
          <button
            className="absolute inset-0 rounded-md"
            aria-expanded={open}
            aria-controls={open ? detailId : undefined}
            onClick={() => onDetails(key)}
            aria-label={t("查看 {name} 详情", { name: env.name + " " + name })}
          />
          <Mark name={name} />
          <span className="min-w-0 flex-1">
            <span className="package-title">
              <strong className="truncate" title={title}>
                {name}
              </strong>
              {first.version && (
                <span className="truncate" title={first.version}>
                  {first.version}
                </span>
              )}
              {offer && (
                <Button
                  size="icon-xs"
                  variant="outline"
                  className="manager-update"
                  aria-label={t("更新 {name} 至 {version}", {
                    name: title,
                    version: offer.latest,
                  })}
                  title={t("更新至 {version}", { version: offer.latest })}
                  onClick={() => onUpdate([offer])}
                >
                  <Download />
                </Button>
              )}
            </span>
            <span
              className="package-caption"
              data-status={status}
              title={(issue && msg(issue.reason)) || undefined}
            >
              <i data-status={status} />
              <span className={issue ? "wrap-anywhere" : "truncate"}>
                {msg(
                  issue?.reason ??
                    ((needsSetup && row.packageScope) || row.category),
                )}
                {!issue &&
                  installs.length > 1 &&
                  " · " + t("{count} 个安装位置", { count: installs.length })}
              </span>
            </span>
          </span>
        </div>
        <div className="package-channel">
          {first.channel?.length ? (
            <>
              <span className="sr-only">{t("安装渠道")}</span>
              <InstallChannel row={row} channel={first.channel} />
            </>
          ) : null}
        </div>
        <div className="package-environment">
          <SystemMark env={env} />
          <EnvironmentName env={env} />
        </div>
        <div className="flex items-center justify-end gap-1 text-muted-foreground">
          {isHidden && (
            <Button
              size="icon-sm"
              variant="ghost"
              title={t("显示")}
              aria-label={t("显示 {name}", { name: title })}
              onClick={() => onShow(row)}
            >
              <Eye />
            </Button>
          )}
          {!isHidden && retry && (
            <Button
              size="icon-sm"
              variant="ghost"
              title={t("重新检测")}
              aria-label={t("重新检测 {name}", { name: title })}
              disabled={!!checking}
              onClick={() => onRecheck(row)}
            >
              <RefreshCw
                className={checking === key ? "animate-spin" : undefined}
              />
            </Button>
          )}
          <Button
            size="sm"
            variant="ghost"
            className="font-normal text-(color:--text) aria-expanded:bg-accent"
            aria-expanded={open}
            aria-controls={open ? detailId : undefined}
            aria-label={title + " · " + (open ? t("收起") : t("详情"))}
            onClick={() => onDetails(key)}
          >
            {open ? t("收起") : t("详情")}
            <ChevronRight
              data-icon="inline-end"
              aria-hidden="true"
              className={open ? "rotate-90" : undefined}
            />
          </Button>
        </div>
        <ManagementSwitch row={row} onManage={onManage} />
        {open && (
          <div
            id={detailId}
            role="region"
            aria-label={title + " · " + t("详情")}
            className="manager-details"
          >
            <Details row={row} checking={checking} onRecheck={onRecheck} />
          </div>
        )}
      </>
    );
  }

  return (
    <section className="package-card" aria-label={t("包管理器列表")}>
      {managed.length > 0 && (
        <SortableGroup rows={managed} onReorder={onReorder}>
          {renderRow}
        </SortableGroup>
      )}
      <div className={needsSetup ? "first-setup" : "package-divider"}>
        {!rows.length ? (
          <span
            className={
              needsSetup
                ? "block p-6 text-sm text-muted-foreground"
                : "col-span-2 pl-3 text-sm text-muted-foreground"
            }
          >
            {needsSetup
              ? t("展开已隐藏的工具，打开开关即可接入。")
              : t("展开已隐藏的工具，点击「显示」即可恢复。")}
          </span>
        ) : needsSetup ? (
          <Banner logos={[...new Set(rows.map((r) => r.name))]}>
            <h2>{t("先接入一个包管理器")}</h2>
            <p>
              {t("在 {envs} 个环境中找到 {count} 个工具。", {
                envs: new Set(rows.map((r) => r.env.id)).size,
                count: rows.length,
              })}
            </p>
            <p>{t("接入后可查看软件包、检查更新和诊断问题。")}</p>
            {available.length > 1 && (
              <Button
                className="mt-3"
                size="sm"
                variant="outline"
                aria-label={t("接入下方 {count} 个工具", {
                  count: available.length,
                })}
                onClick={() =>
                  onManage(
                    available.map((r) => r.key),
                    true,
                  )
                }
              >
                <CheckCheck />
                {t("全部接入")}
              </Button>
            )}
          </Banner>
        ) : !managed.length ? (
          <h2 className="pl-3 text-sm text-muted-foreground">
            {t("未设置")} {available.length}
          </h2>
        ) : (
          hasMore && (
            <Button
              variant="ghost"
              size="sm"
              className="font-normal text-muted-foreground hover:text-foreground"
              aria-expanded={expanded}
              aria-controls="available-tools"
              onClick={() => onExpand(!expanded)}
            >
              {expanded ? t("收起") : expandLabel}
              {expanded ? (
                <ChevronUp data-icon="inline-end" />
              ) : (
                <ChevronDown data-icon="inline-end" />
              )}
            </Button>
          )
        )}
        {!needsSetup && (
          <Button
            variant="ghost"
            size="sm"
            className="font-normal text-muted-foreground hover:text-foreground"
            aria-haspopup="dialog"
            title={t("批量管理")}
            onClick={onSettings}
          >
            <ListChecks data-icon="inline-start" />
            {t("批量管理")}
          </Button>
        )}
      </div>
      <div id="available-tools" hidden={!expanded || !hasMore}>
        {managed.length > 0 && available.length > 0 && (
          <h2>
            {t("未设置")} <span>{available.length}</span>
          </h2>
        )}
        {expanded && available.length > 0 && (
          <SortableGroup rows={available} onReorder={onReorder}>
            {renderRow}
          </SortableGroup>
        )}
        {expanded && hiddenRows.length > 0 && (
          <Collapsible
            className="border-t first:border-t-0"
            key={
              hiddenRows.some((row) => row.key === detailKey)
                ? "details"
                : "list"
            }
            defaultOpen={
              hiddenRows.some((row) => row.key === detailKey) ||
              (managed.length > 0 && available.length === 0)
            }
          >
            <CollapsibleTrigger
              render={<Button variant="ghost" size="sm" />}
              className="my-1.5 ml-3 font-normal text-(color:--text) aria-expanded:[&>svg]:rotate-90"
            >
              {t("已隐藏（{count}）", { count: hiddenRows.length })}
              <ChevronRight
                data-icon="inline-end"
                className="transition-transform"
              />
            </CollapsibleTrigger>
            <CollapsiblePanel
              onTransitionEnd={(event) => {
                const panel = event.currentTarget;
                if (
                  event.target === panel &&
                  event.propertyName === "height" &&
                  panel.offsetHeight
                ) {
                  panel
                    .querySelector(".manager-details, li:has(.manager-details)")
                    ?.scrollIntoView({ block: "nearest" });
                }
              }}
            >
              <ul aria-label={t("已隐藏")}>
                {hiddenRows.map((row) => (
                  <li key={row.key} className="package-row" data-state="hidden">
                    {renderRow(row, true)}
                  </li>
                ))}
              </ul>
            </CollapsiblePanel>
          </Collapsible>
        )}
      </div>
    </section>
  );
}
