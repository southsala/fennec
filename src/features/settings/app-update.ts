import type { AppRelease } from "../../mygo";

export const appUpdateKey = "fennec.app-update.v1";
const day = 24 * 60 * 60 * 1000;

export type AppUpdateHistory = {
  checkedAt: number;
  skipped: string;
};

export function readAppUpdateHistory(
  storage: Pick<Storage, "getItem">,
): AppUpdateHistory {
  try {
    const saved = JSON.parse(storage.getItem(appUpdateKey) ?? "null");
    return {
      checkedAt: Number.isSafeInteger(saved?.checkedAt) ? saved.checkedAt : 0,
      skipped: typeof saved?.skipped === "string" ? saved.skipped : "",
    };
  } catch {
    return { checkedAt: 0, skipped: "" };
  }
}

// Leave startup free for the local scan. A clock rollback must not block checks.
export function appCheckDelay(checkedAt: number, now: number) {
  const elapsed = now - checkedAt;
  return elapsed < 0 || !checkedAt ? 5000 : Math.max(5000, day - elapsed);
}

export function showAppRelease(
  release: AppRelease,
  history: AppUpdateHistory,
  manual: boolean,
) {
  return manual || (release.available && release.version !== history.skipped);
}

// Tidy the common headings and bullets in GitHub's generated release notes.
// The result stays plain text, including any HTML or links from the release.
export function plainReleaseNotes(body: string) {
  return body
    .replace(/^#{1,6}[ \t]+/gm, "")
    .replace(/^[-*][ \t]+/gm, "• ")
    .replace(/\*\*([^*\r\n]+)\*\*/g, "$1");
}
