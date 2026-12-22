import { isMyGo, onWindowActive, runtime, windowActive } from "mygo-runtime";
import { Desktop, events } from "@/mygo";

export const windows = isMyGo()
  ? runtime().platform === "win32"
  : navigator.platform.startsWith("Win");

export const macOS = isMyGo()
  ? runtime().platform === "darwin"
  : navigator.platform.startsWith("Mac");

// A newly created hidden MyGo window can report active before its first focus.
let visible = !isMyGo();
if (isMyGo()) {
  let changed = false;
  function update(value: boolean) {
    visible = value;
    window.dispatchEvent(new Event("fennec-visibility"));
  }
  events.windowVisible.on((value) => {
    changed = true;
    update(value);
  });
  void Desktop.visible()
    .then((value) => {
      if (!changed) update(value);
    })
    .catch(() => update(true));
}

function foreground() {
  return (
    visible &&
    !document.hidden &&
    (isMyGo() ? windowActive() !== false : document.hasFocus())
  );
}

export function watchForeground(listener: (active: boolean) => void) {
  const report = () => listener(foreground());
  const unsubscribe = isMyGo()
    ? onWindowActive((active) =>
        listener(visible && active && !document.hidden),
      )
    : undefined;
  if (!isMyGo()) {
    window.addEventListener("focus", report);
    window.addEventListener("blur", report);
  }
  document.addEventListener("visibilitychange", report);
  window.addEventListener("fennec-visibility", report);
  report();
  return () => {
    unsubscribe?.();
    window.removeEventListener("focus", report);
    window.removeEventListener("blur", report);
    document.removeEventListener("visibilitychange", report);
    window.removeEventListener("fennec-visibility", report);
  };
}

// Let requests already sent to the native scanner finish. Pause the queue between requests.
export async function waitForForeground() {
  if (foreground()) return;
  await new Promise<void>((resolve) => {
    const unsubscribe = watchForeground((active) => {
      if (active) {
        unsubscribe();
        resolve();
      }
    });
  });
}
