import type { CachedInventory, Inventory, Result } from "@/mygo";

type Scanner = {
  restore?(): Promise<CachedInventory>;
  list(): Promise<Inventory>;
  inspect(id: string): Promise<Result>;
};
export type Snapshot = Inventory & {
  results: Result[];
  cached?: CachedInventory;
};

async function collect(scanner: Scanner): Promise<Snapshot> {
  const inventory = await scanner.list();
  const queue = [...inventory.envs];
  const results: Result[] = [];
  async function worker() {
    for (let env = queue.shift(); env; env = queue.shift()) {
      try {
        results.push(await scanner.inspect(env.id));
      } catch (error) {
        results.push({ env, error: String(error), managers: [] });
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(3, queue.length) }, worker));
  results.sort(
    (a, b) =>
      Number(a.env.wsl) - Number(b.env.wsl) ||
      a.env.name.localeCompare(b.env.name),
  );
  return { ...inventory, results };
}

export const scanIntervalMinutes = 5;
const interval = scanIntervalMinutes * 60_000;

export function startAutoScan(
  scanner: Scanner,
  subscribe: ((listener: (active: boolean) => void) => () => void) | undefined,
  publish: (snapshot: Snapshot) => void,
  fail: (message: string) => void,
) {
  let stopped = false;
  let active = true;
  let restoring = !!scanner.restore;
  let running: Promise<Snapshot | undefined> | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let deadline = 0;
  let remaining = 0;

  function schedule() {
    if (restoring || stopped || !active || running || timer !== undefined)
      return;
    if (!remaining) {
      void refresh();
      return;
    }
    deadline = Date.now() + remaining;
    timer = setTimeout(refresh, remaining);
  }

  function refresh(): Promise<Snapshot | undefined> {
    if (stopped) return Promise.resolve(undefined);
    restoring = false;
    if (running) return running;
    clearTimeout(timer);
    timer = undefined;
    running = collect(scanner)
      .then((snapshot) => {
        if (stopped) return;
        publish(snapshot);
        return snapshot;
      })
      .catch((error) => {
        if (!stopped) fail("无法读取本机环境。" + String(error));
        return undefined;
      })
      .finally(() => {
        running = undefined;
        remaining = interval;
        schedule();
      });
    return running;
  }

  const unsubscribe = subscribe?.((next) => {
    if (active === next) return;
    active = next;
    if (active) schedule();
    else if (timer !== undefined) {
      remaining = Math.max(0, Math.min(interval, deadline - Date.now()));
      clearTimeout(timer);
      timer = undefined;
    }
  });
  if (scanner.restore) {
    void scanner
      .restore()
      .then((saved) => {
        if (!restoring || stopped || !saved?.stamp || !saved.results?.length)
          return;
        remaining = saved.incomplete
          ? 0
          : Math.max(
              0,
              Math.min(interval, saved.stamp + interval - Date.now()),
            );
        publish({
          envs: saved.envs,
          results: saved.results,
          warning: "",
          cached: saved,
        });
      })
      .catch(() => {
        /* An unreadable cache falls back to normal discovery. */
      })
      .finally(() => {
        restoring = false;
        schedule();
      });
  } else schedule();
  function stop() {
    stopped = true;
    clearTimeout(timer);
    unsubscribe?.();
  }
  return { stop, refresh };
}
