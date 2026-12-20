import type { PackageInfo } from "./mygo";

export function createPackageInfoCache() {
  const entries = new Map<string, PackageInfo>();
  const pending = new Map<string, Promise<void>>();
  const watchers = new Map<string, Set<() => void>>();

  function subscribe(key: string, notify: () => void) {
    const listeners = watchers.get(key) ?? new Set<() => void>();
    listeners.add(notify);
    watchers.set(key, listeners);
    return () => {
      listeners.delete(notify);
      if (!listeners.size) watchers.delete(key);
    };
  }

  function publish(key: string, info: PackageInfo) {
    entries.set(key, info);
    if (entries.size > 512) {
      for (const old of entries.keys()) {
        if (!watchers.has(old)) {
          entries.delete(old);
          break;
        }
      }
    }
    watchers.get(key)?.forEach((notify) => notify());
  }

  function refresh(
    key: string,
    restore: () => Promise<PackageInfo>,
    read: () => Promise<PackageInfo>,
  ) {
    const current = pending.get(key);
    if (current) return current;
    // A slow disk read must never replace a newer live result.
    if (!entries.has(key)) {
      void restore()
        .then((saved) => {
          if (!entries.has(key) && Object.values(saved).some(Boolean))
            publish(key, saved);
        })
        .catch(() => {});
    }
    const request = read()
      .then((info) => {
        if (Object.values(info).some(Boolean)) publish(key, info);
      })
      .finally(() => pending.delete(key));
    pending.set(key, request);
    return request;
  }

  return {
    subscribe,
    refresh,
    get: (key: string) => entries.get(key),
    busy: () => pending.size,
  };
}
