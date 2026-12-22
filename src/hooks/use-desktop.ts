import { useEffect, useEffectEvent, useRef, useState } from "react";
import { isMyGo } from "mygo-runtime";
import { windows, watchForeground } from "@/lib/foreground";
import {
  Desktop,
  Packages,
  events,
  type Behavior,
  type PackageList,
  type PendingVersion,
} from "@/mygo";
import {
  hostSources,
  hostUpdates,
  startBackgroundChecks,
} from "@/lib/background";
import { packageScope, type Row } from "@/features/managers/management";

const native = windows && isMyGo();
export type RunSettings = Behavior & { login: boolean };

export function useDesktop({
  selected,
  rows,
  data,
  english,
  busy,
  action,
  failed,
}: {
  selected: ReadonlySet<string>;
  rows: Row[];
  data: Record<string, PackageList>;
  english: boolean;
  busy: boolean;
  action: (name: string) => void;
  failed: () => void;
}) {
  const [settings, setSettings] = useState<RunSettings>();
  const [saving, setSaving] = useState(false);
  const [background, setBackground] = useState<{
    base: typeof data;
    count: number;
  }>();
  const notified = useRef("");
  useEffect(() => {
    if (!native) return;
    void Promise.all([Desktop.behavior(), Desktop.openAtLogin()])
      .then(([behavior, login]) => setSettings({ ...behavior, login }))
      .catch(failed);
  }, []);
  const handleAction = useEffectEvent((name: string) => {
    if (!busy) action(name);
  });
  useEffect(() => {
    if (native) return events.trayAction.on((name) => handleAction(name));
  }, []);

  async function change(patch: Partial<RunSettings>) {
    if (!settings || saving) return;
    setSaving(true);
    try {
      const { login, ...behavior } = settings;
      if (patch.login !== undefined) {
        await Desktop.setOpenAtLogin(patch.login);
        setSettings({ ...behavior, login: await Desktop.openAtLogin() });
      } else {
        const updated = await Desktop.saveBehavior({ ...behavior, ...patch });
        setSettings({ ...updated, login });
      }
    } catch {
      failed();
    } finally {
      setSaving(false);
    }
  }

  const enabled = settings?.tray && !busy;
  const hours = settings?.hours;
  const notify = settings?.notify;
  useEffect(() => {
    setBackground(undefined);
    if (!enabled || !hours) return;
    const names = hostSources(selected);
    if (!names.length) return;
    const checked = new Map<string, PendingVersion[]>();
    return startBackgroundChecks(
      hours,
      watchForeground,
      async (signal) => {
        const results = await Packages.backgroundUpdates.with({ signal })(
          names,
        );
        if (signal.aborted || !results.length) return;
        for (const { name, updates } of results) checked.set(name, updates);
        const updates = hostUpdates(names, data, checked);
        setBackground({ base: data, count: updates.length });
        const key = JSON.stringify(updates);
        if (notify && updates.length && key !== notified.current) {
          void Desktop.notifyUpdates(updates.length).catch(console.warn);
        }
        notified.current = key;
      },
      () => handleAction("rescan"),
    );
  }, [enabled, hours, notify, selected, data]);

  // A background probe never replaces the installation paths used by commands.
  // Drop its counts when the next foreground inventory arrives.
  let count = 0;
  if (settings?.tray) {
    const sources = rows.filter((row) => row.supportsPackages);
    count =
      background?.base === data
        ? packageScope(
            sources.filter((row) => row.env.wsl),
            "",
            data,
          ).updateCount + background.count
        : packageScope(sources, "", data).updateCount;
  }
  useEffect(() => {
    if (native)
      void Desktop.trayStatus(english, busy, count).catch(console.warn);
  }, [english, busy, count]);
  return { settings, change, saving };
}
