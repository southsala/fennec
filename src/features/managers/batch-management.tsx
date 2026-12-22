import { useI18n } from "@/i18n";
import { useState } from "react";
import { StateArt } from "@/components/shared/visuals";
import { Search, X, Eye, EyeOff, ListChecks } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DialogClose,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPanel,
  DialogTitle,
} from "@/components/ui/dialog";
import { Empty, EmptyTitle } from "@/components/ui/empty";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import {
  matchesSearch,
  selectMatches,
  setHidden,
  type Row,
} from "./management";
import { Mark } from "@/components/shared/marks";

export function BatchManagement({
  rows,
  hidden,
  onHidden,
}: {
  rows: Row[];
  hidden: Set<string>;
  onHidden: (next: Set<string>) => void;
}) {
  const { t, msg } = useI18n();
  const [query, setQuery] = useState("");
  const [selection, setSelection] = useState(new Set<string>());
  const [result, setResult] = useState("");
  const [failed, setFailed] = useState(false);
  const matches = rows.filter((row) => matchesSearch(row, query, msg));
  const selected = rows.filter((row) => selection.has(row.key));
  const hiddenCount = selected.filter((row) => hidden.has(row.key)).length;
  const outsideSearch =
    selected.length - matches.filter((row) => selection.has(row.key)).length;

  function choose(next: Set<string>) {
    setSelection(next);
    setResult("");
    setFailed(false);
  }

  function apply(hide: boolean) {
    const keys = selected
      .filter((row) => hidden.has(row.key) !== hide)
      .map((row) => row.key);
    if (!keys.length) return;
    try {
      onHidden(setHidden(localStorage, hidden, keys, hide));
      choose(new Set());
      setResult(
        t(
          hide ? "已隐藏 {count} 个包管理器" : "已取消隐藏 {count} 个包管理器",
          { count: keys.length },
        ),
      );
    } catch {
      setFailed(true);
    }
  }

  return (
    <>
      <DialogHeader className="shrink-0 gap-3 pt-5">
        <DialogTitle className="flex items-center gap-3">
          <span className="visual-icon">
            <ListChecks />
          </span>
          {t("批量管理")}
        </DialogTitle>
        <DialogDescription>
          {t("隐藏仅影响列表显示。已接入的工具仍会参与诊断和更新检查。")}
        </DialogDescription>
        <InputGroup>
          <InputGroupAddon>
            <Search />
          </InputGroupAddon>
          <InputGroupInput
            size="lg"
            autoFocus
            aria-label={t("搜索包管理器")}
            placeholder={t("搜索名称、环境、版本或路径…")}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
          {query && (
            <InputGroupAddon align="inline-end">
              <Button
                size="icon-xs"
                variant="ghost"
                aria-label={t("清除搜索")}
                onClick={() => setQuery("")}
              >
                <X />
              </Button>
            </InputGroupAddon>
          )}
        </InputGroup>
        <div className="-mx-2 flex flex-wrap gap-1">
          <Button
            size="sm"
            variant="ghost"
            disabled={!matches.length}
            onClick={() => choose(selectMatches(selection, matches, "all"))}
          >
            {t("全选搜索结果")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!matches.length}
            onClick={() => choose(selectMatches(selection, matches, "invert"))}
          >
            {t("反选搜索结果")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!matches.some((row) => !row.managed)}
            onClick={() =>
              choose(selectMatches(selection, matches, "unmanaged"))
            }
          >
            {t("选择未接入项")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!selected.length}
            onClick={() => choose(new Set())}
          >
            {t("清空选择")}
          </Button>
        </div>
        <div
          role="status"
          className="flex items-center justify-between gap-2 rounded-lg bg-muted px-3 py-2 text-caption text-muted-foreground"
        >
          <span>
            {t("已选择 {count} 个包管理器", { count: selected.length })}
            {outsideSearch > 0 &&
              t("（含搜索结果外的 {count} 项）", { count: outsideSearch })}
          </span>
          <span className="inline-flex shrink-0 items-center gap-1.5">
            <EyeOff size={14} />
            {t("{count} 项已隐藏", { count: hiddenCount })}
          </span>
        </div>
        {failed && (
          <Alert variant="error">
            <AlertDescription>
              {t("未能保存显示设置，请重试。")}
            </AlertDescription>
          </Alert>
        )}
      </DialogHeader>
      <DialogPanel scrollFade={false} className="pb-3">
        <ul aria-label={t("批量选择包管理器")}>
          {matches.map((row) => {
            const name = row.env.wsl
              ? row.name + " · WSL " + row.env.name
              : row.name;
            const isHidden = hidden.has(row.key);
            return (
              <li key={row.key}>
                <label className="flex min-h-12 cursor-pointer items-center gap-3 rounded-lg px-2 text-sm hover:bg-muted has-[[data-checked]]:bg-muted">
                  <Checkbox
                    checked={selection.has(row.key)}
                    aria-label={name}
                    onCheckedChange={() =>
                      choose(selectMatches(selection, [row], "invert"))
                    }
                  />
                  <Mark name={row.name} />
                  <span className="min-w-0 flex-1 truncate" title={name}>
                    {name}
                  </span>
                  <span className="text-caption text-muted-foreground">
                    {msg(row.category)}
                  </span>
                  {row.managed && (
                    <span className="text-sm text-muted-foreground">
                      {t("已接入")}
                    </span>
                  )}
                  <span
                    className={
                      isHidden
                        ? "text-sm text-foreground"
                        : "text-sm text-muted-foreground"
                    }
                  >
                    {isHidden ? (
                      <EyeOff size={15} className="mr-1 inline" />
                    ) : (
                      <Eye size={15} className="mr-1 inline" />
                    )}
                    {isHidden ? t("已隐藏") : t("未隐藏")}
                  </span>
                </label>
              </li>
            );
          })}
        </ul>
        {!matches.length && (
          <Empty>
            <StateArt kind="search" />
            <EmptyTitle>{t("没有匹配的包管理器")}</EmptyTitle>
          </Empty>
        )}
      </DialogPanel>
      {result && (
        <p role="status" className="shrink-0 px-6 py-3 text-sm">
          {result}
        </p>
      )}
      <DialogFooter className="shrink-0">
        <Button
          variant="ghost"
          disabled={hiddenCount === selected.length}
          onClick={() => apply(true)}
        >
          {t("隐藏所选")}
        </Button>
        <Button
          variant="ghost"
          disabled={!hiddenCount}
          onClick={() => apply(false)}
        >
          {t("取消隐藏所选")}
        </Button>
        <DialogClose render={<Button className="ml-auto" />}>
          {t("完成")}
        </DialogClose>
      </DialogFooter>
    </>
  );
}
