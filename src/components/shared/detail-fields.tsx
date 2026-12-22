import { useI18n } from "@/i18n";
import { useEffect, useState } from "react";
import {
  ArrowRight,
  Check,
  CircleCheck,
  Copy,
  FolderOpen,
  Tag,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Desktop } from "@/mygo";

export function CopyValue({ value, label }: { value: string; label: string }) {
  const { t } = useI18n();
  const [status, setStatus] = useState<"" | "copied" | "failed">("");
  useEffect(() => {
    if (!status) return;
    const timer = setTimeout(() => setStatus(""), 2000);
    return () => clearTimeout(timer);
  }, [status]);
  async function copy() {
    try {
      await Desktop.copy(value);
      setStatus("copied");
    } catch {
      setStatus("failed");
    }
  }
  const title = t("复制{label}", { label });
  const feedback =
    status === "copied" ? t("已复制") : status ? t("复制失败，请手动复制") : "";
  return (
    <>
      <Button
        variant="ghost"
        size="icon-xs"
        aria-label={title}
        title={feedback || title}
        onClick={copy}
      >
        {status === "copied" ? (
          <Check className="text-success-foreground" />
        ) : (
          <Copy />
        )}
      </Button>
      <span
        role="status"
        className={
          status === "failed"
            ? "text-xs text-destructive-foreground"
            : "sr-only"
        }
      >
        {feedback}
      </span>
    </>
  );
}

export function PathField({ envId, value }: { envId: string; value: string }) {
  const { t } = useI18n();
  const [failed, setFailed] = useState(false);
  async function openFolder() {
    setFailed(false);
    try {
      await Desktop.openPackageFolder(envId, value);
    } catch {
      setFailed(true);
    }
  }
  return (
    <div className="flex flex-col gap-1.5">
      <div className="text-sm font-semibold">{t("安装位置")}</div>
      <div
        className={
          value
            ? "flex items-start gap-1 rounded-lg bg-muted py-2 pr-2 pl-3"
            : ""
        }
      >
        {value ? (
          <>
            <code className="min-w-0 flex-1 select-text text-sm leading-6 wrap-anywhere">
              {value.split(/(?<=[/\\])/).map((part, index) => (
                <span key={index}>
                  {part}
                  <wbr />
                </span>
              ))}
            </code>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={t("打开所在目录")}
              title={t("打开所在目录")}
              onClick={openFolder}
            >
              <FolderOpen />
            </Button>
            <CopyValue label={t("安装位置")} value={value} />
          </>
        ) : null}
      </div>
      {failed && (
        <p role="alert" className="text-sm text-destructive-foreground">
          {t("无法打开所在目录，请检查路径和运行环境。")}
        </p>
      )}
    </div>
  );
}

export function VersionSummary({
  current,
  latest,
  canUpdate,
  resolveOnUpdate,
}: {
  current: string;
  latest: string;
  canUpdate: boolean;
  resolveOnUpdate: boolean;
}) {
  const { t } = useI18n();
  const available = canUpdate && !!latest && latest !== current;
  const upToDate = !!latest && latest === current;
  const status = upToDate
    ? t("已是最新")
    : latest || (resolveOnUpdate ? t("更新时确定") : "");
  const compare = !!status;
  return (
    <dl className="flex items-center gap-4 rounded-xl border bg-muted/60 px-4 py-3 text-sm">
      <div
        className={
          compare
            ? "min-w-0 flex-1"
            : "flex w-full min-w-0 items-center justify-between gap-4"
        }
      >
        <dt className="flex shrink-0 items-center gap-1.5 text-muted-foreground">
          <Tag className="size-3.5" />
          {t("当前版本")}
        </dt>
        <dd className="min-w-0 select-text text-lg font-semibold tabular-nums wrap-anywhere">
          {current}
        </dd>
      </div>
      {compare && (
        <>
          <div className="flex w-7 shrink-0 justify-center">
            {available ? (
              <ArrowRight className="size-6 rounded-full bg-success/10 p-1 text-success-foreground" />
            ) : (
              <span className="h-9 border-l" />
            )}
          </div>
          <div className="min-w-0 flex-1">
            <dt className="font-bold">{t("最新版本")}</dt>
            <dd
              className={
                "flex min-h-7 items-center gap-1.5 select-text font-bold tabular-nums wrap-anywhere " +
                (available
                  ? "text-lg text-success-foreground"
                  : upToDate
                    ? "text-success-foreground"
                    : "text-muted-foreground")
              }
            >
              {upToDate && <CircleCheck className="size-4" />}
              {status}
            </dd>
          </div>
        </>
      )}
    </dl>
  );
}
