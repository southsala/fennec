import { useEffect, useState } from "react";
import { Combobox } from "@base-ui/react/combobox";
import { Check, ChevronDown, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useI18n } from "@/i18n";
import { Scanner, type PackageRequest, type PackageList } from "./mygo";

export function InstallVersion({
  req,
  list,
  disabled,
  onSelect,
}: {
  req: PackageRequest;
  list?: PackageList;
  disabled: boolean;
  onSelect: (version: string) => void;
}) {
  const { t } = useI18n();
  const [open, setOpen] = useState(false);
  const [versions, setVersions] = useState<string[]>();
  const [failed, setFailed] = useState(false);
  const installed = new Set(
    list?.items.filter((p) => p.id === req.id).map((p) => p.version),
  );
  useEffect(() => {
    if (!open || versions) return;
    const controller = new AbortController();
    const { signal } = controller;
    Scanner.packageVersions
      .with({ signal })(req)
      .then(
        (items) => {
          if (!signal.aborted) setVersions(items);
        },
        () => {
          if (!signal.aborted) setFailed(true);
        },
      );
    return () => controller.abort();
  }, [open, versions, req]);
  const latest = t("最新版本");
  return (
    <Combobox.Root<string>
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) setFailed(false);
      }}
      disabled={disabled}
      items={[latest, ...(versions ?? [])]}
      value={req.latest || latest}
      onValueChange={(v) => {
        if (v && v !== (req.latest || latest)) onSelect(v === latest ? "" : v);
      }}
      autoHighlight
      filter={(v, q) => v.toLowerCase().startsWith(q.trim().toLowerCase())}
    >
      <div className="flex items-center justify-between gap-4 text-sm">
        <Combobox.Label className="text-muted-foreground">
          {t("安装版本")}
        </Combobox.Label>
        <Combobox.Trigger
          render={
            <Button
              variant="outline"
              className="min-w-44 max-w-72 justify-between font-normal"
            />
          }
        >
          <span className="truncate tabular-nums">{req.latest || latest}</span>
          <ChevronDown className="text-muted-foreground" />
        </Combobox.Trigger>
      </div>
      <Combobox.Portal>
        <Combobox.Positioner align="end" sideOffset={5} className="z-[60]">
          <Combobox.Popup className="flex max-h-[min(20rem,var(--available-height))] w-64 flex-col overflow-hidden rounded-xl border bg-popover text-sm text-popover-foreground shadow-lg">
            <div className="flex items-center gap-2 border-b px-3 py-2">
              <Search className="size-4 shrink-0 text-muted-foreground" />
              <Combobox.Input
                className="min-w-0 flex-1 outline-none"
                aria-label={t("搜索版本号…")}
                placeholder={t("搜索版本号…")}
              />
            </div>
            <Combobox.List className="min-h-0 overflow-y-auto overscroll-contain p-1 empty:p-0">
              {(v: string) => (
                <Combobox.Item
                  key={v}
                  value={v}
                  disabled={installed.has(v)}
                  className="flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1.5 tabular-nums data-highlighted:bg-accent data-highlighted:text-accent-foreground data-disabled:cursor-default data-disabled:text-muted-foreground"
                >
                  <span className="flex-1 truncate" title={v}>
                    {v}
                  </span>
                  {installed.has(v) && (
                    <span className="text-xs">{t("已安装")}</span>
                  )}
                  <Combobox.ItemIndicator>
                    <Check className="size-4" />
                  </Combobox.ItemIndicator>
                </Combobox.Item>
              )}
            </Combobox.List>
            {versions?.length ? (
              <Combobox.Empty className="p-3 text-center text-muted-foreground empty:hidden">
                {t("没有匹配的版本")}
              </Combobox.Empty>
            ) : (
              <Combobox.Status className="p-3 text-center text-xs text-muted-foreground">
                {failed
                  ? t("未能加载版本，重新展开可重试。")
                  : versions
                    ? t("未找到可选版本")
                    : t("正在获取版本…")}
              </Combobox.Status>
            )}
          </Combobox.Popup>
        </Combobox.Positioner>
      </Combobox.Portal>
    </Combobox.Root>
  );
}
