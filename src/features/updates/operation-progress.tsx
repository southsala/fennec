import { useRef, useState } from "react";
import { useI18n } from "@/i18n";
import {
  CircleCheck,
  CircleAlert,
  Clock3,
  LoaderCircle,
  RefreshCw,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { retryIndices, updateSequentially, type Outcome } from "./updates";
import fox from "@/assets/fox.svg";

// The queue holds original indices, so a retry never changes the target or repeats a success.
export function useOperations<T>(
  items: T[],
  onRunning: (v: boolean) => void,
  apply: (item: T) => Promise<string>,
) {
  const [results, setResults] = useState<(Outcome | undefined)[]>(() =>
    items.map(() => undefined),
  );
  const [review, setReview] = useState(() => new Set(items.map((_, i) => i)));
  const lock = useRef(false);
  const [running, setRunning] = useState(false);
  const completed = results.filter(Boolean).length;
  const failed = retryIndices(results);
  const done = completed === items.length && !running && !review.size;
  const active = running ? results.findIndex((r) => !r) : -1;
  function retry(i?: number) {
    if (done) setReview(new Set(retryIndices(results, i)));
  }
  async function confirm() {
    if (lock.current || !review.size) return;
    lock.current = true;
    setResults((old) => old.map((v, i) => (review.has(i) ? undefined : v)));
    setReview(new Set());
    setRunning(true);
    onRunning(true);
    try {
      await updateSequentially(
        [...review],
        (i) => apply(items[i]),
        (outcome, i) =>
          setResults((old) => old.map((v, j) => (j === i ? outcome : v))),
      );
    } finally {
      lock.current = false;
      setRunning(false);
      onRunning(false);
    }
  }
  return {
    results,
    review,
    running,
    completed,
    failed,
    active,
    done,
    retry,
    confirm,
  };
}
export function OperationProgress({
  results,
  name,
}: {
  results: (Outcome | undefined)[];
  name?: string;
}) {
  const { t } = useI18n();
  const total = results.length;
  const completed = results.filter(Boolean).length;
  const failed = retryIndices(results).length;
  const ok = completed - failed;
  const waiting = total - completed - (name ? 1 : 0);
  return (
    <div className="progress-overview" role="status">
      <div
        className="progress-ring"
        aria-hidden
        style={{
          background:
            "conic-gradient(var(--success) " +
            (100 * ok) / total +
            "%,var(--destructive) 0 " +
            (100 * completed) / total +
            "%,var(--border) 0)",
        }}
      >
        <b>
          {completed} / {total}
        </b>
      </div>
      <div className="min-w-0 flex-1">
        <div className="truncate font-semibold" title={name}>
          {name ? t("正在处理") + " · " + name : t("处理完成")}
        </div>
        <span className="sr-only">
          {t("已处理 {count} / {total} 项", { count: completed, total })}
        </span>
        <div className="mt-1 flex flex-wrap gap-1.5">
          <span className="status-tag good">
            {t("成功 {count}", { count: ok })}
          </span>
          {failed > 0 && (
            <span className="status-tag bad">
              {t("失败 {count}", { count: failed })}
            </span>
          )}
          {waiting > 0 && (
            <span className="status-tag">
              {t("等待 {count}", { count: waiting })}
            </span>
          )}
        </div>
      </div>
      {!failed && <img alt="" src={fox} />}
    </div>
  );
}
export function OperationStatus({
  result,
  active,
}: {
  result?: Outcome;
  active: boolean;
}) {
  const { t } = useI18n();
  const Icon = result
    ? result.ok
      ? CircleCheck
      : CircleAlert
    : active
      ? LoaderCircle
      : Clock3;
  return (
    <span
      className={
        "status-tag ml-auto " +
        (result ? (result.ok ? "good" : "bad") : active ? "current" : "")
      }
    >
      <Icon className={active ? "animate-spin" : ""} size={14} />
      {result
        ? result.ok
          ? t("已完成")
          : t("未完成")
        : active
          ? t("进行中")
          : t("等待中")}
    </span>
  );
}
export function RetryButton({
  retry,
  count,
}: {
  retry: () => void;
  count?: number;
}) {
  const { t } = useI18n();
  return (
    <Button size="sm" variant="outline" onClick={retry}>
      <RefreshCw />
      {count ? t("重试失败项（{count}）", { count }) : t("重试此项")}
    </Button>
  );
}
