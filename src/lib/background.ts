import type { PackageList, PendingVersion } from "@/mygo";

export function hostSources(selected: ReadonlySet<string>) {
  const names: string[] = [];
  for (const key of selected) {
    try {
      const pair: unknown = JSON.parse(key);
      if (
        Array.isArray(pair) &&
        pair.length === 2 &&
        pair[0] === "host" &&
        typeof pair[1] === "string"
      )
        names.push(pair[1]);
    } catch {
      // Ignore malformed or obsolete connection keys.
    }
  }
  return names;
}

// Compare package identities and target versions, since the count may stay the same.
export function hostUpdates(
  names: string[],
  data: Record<string, PackageList>,
  checked: ReadonlyMap<string, PendingVersion[]>,
) {
  return names
    .flatMap((name) =>
      (
        checked.get(name) ??
        (data[JSON.stringify(["host", name])]?.items ?? []).filter(
          (item) => item.update,
        )
      ).map((item) =>
        JSON.stringify([
          name,
          item.id,
          item.version,
          item.latest,
          item.location,
        ]),
      ),
    )
    .sort();
}

export function startBackgroundChecks(
  hours: number,
  subscribe: (listener: (active: boolean) => void) => () => void,
  check: (signal: AbortSignal) => Promise<void>,
  refresh: () => void,
) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let request: AbortController | undefined;
  let dirty = false;
  let active = true;
  function schedule() {
    timer = setTimeout(async () => {
      const controller = new AbortController();
      request = controller;
      try {
        await check(controller.signal);
        if (!controller.signal.aborted) dirty = true;
      } catch (error) {
        if (!controller.signal.aborted) console.warn(error);
      } finally {
        if (!controller.signal.aborted) schedule();
      }
    }, hours * 3_600_000);
  }
  function cancel() {
    clearTimeout(timer);
    request?.abort();
  }
  const unsubscribe = subscribe((next) => {
    if (active === next) return;
    active = next;
    if (!next) schedule();
    else {
      cancel();
      if (dirty) refresh();
      dirty = false;
    }
  });
  return () => {
    cancel();
    unsubscribe();
  };
}
