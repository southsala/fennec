import { useEffect, useEffectEvent, useRef, useState } from "react";
import { isMyGo } from "mygo-runtime";
import { version } from "../../../mygo.json";
import { watchForeground } from "@/lib/foreground";
import { Desktop, type AppRelease } from "@/mygo";
import {
  appCheckDelay,
  appUpdateKey,
  readAppUpdateHistory,
  showAppRelease,
  type AppUpdateHistory,
} from "./app-update";

export function useAppUpdate(automatic: boolean) {
  const [history, setHistory] = useState(() =>
    readAppUpdateHistory(localStorage),
  );
  const [release, setRelease] = useState<AppRelease | null>(null);
  const [failed, setFailed] = useState(false);
  const [checking, setChecking] = useState(false);
  const pending = useRef(false);

  function remember(next: AppUpdateHistory) {
    setHistory(next);
    try {
      localStorage.setItem(appUpdateKey, JSON.stringify(next));
    } catch {
      // Keep throttling checks for this session even if storage is unavailable.
    }
  }

  async function check(manual: boolean) {
    if (pending.current || !isMyGo()) return;
    pending.current = true;
    setChecking(true);
    setFailed(false);
    try {
      const result = await Desktop.checkAppUpdate(version);
      setRelease(showAppRelease(result, history, manual) ? result : null);
    } catch {
      setFailed(manual);
      if (manual) setRelease(null);
    } finally {
      remember({ ...history, checkedAt: Date.now() });
      pending.current = false;
      setChecking(false);
    }
  }

  const checkAutomatically = useEffectEvent(() => void check(false));
  useEffect(() => {
    if (!automatic || !isMyGo() || checking) return;
    let timer: number | undefined;
    const stop = watchForeground((active) => {
      window.clearTimeout(timer);
      if (active) {
        timer = window.setTimeout(
          checkAutomatically,
          appCheckDelay(history.checkedAt, Date.now()),
        );
      }
    });
    return () => {
      window.clearTimeout(timer);
      stop();
    };
  }, [automatic, checking, history.checkedAt]);

  function dismiss(skip: boolean) {
    if (!release?.available || pending.current) return;
    remember({ checkedAt: Date.now(), skipped: skip ? release.version : "" });
    setRelease(null);
  }

  return { release, failed, checking, check: () => check(true), dismiss };
}
