import { ArrowUpCircle, ExternalLink, RefreshCw } from "lucide-react";
import { isMyGo } from "mygo-runtime";
import { version, license } from "../../../mygo.json";
import { useI18n } from "@/i18n";
import { Banner } from "@/components/shared/visuals";
import { Alert, AlertAction, AlertTitle } from "@/components/ui/alert";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  type DialogCreateHandle,
  DialogDescription,
  DialogFooter,
  DialogPanel,
  DialogPopup,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Switch } from "@/components/ui/switch";
import { plainReleaseNotes } from "./app-update";
import { useAppUpdate } from "./use-app-update";

const releasesUrl = "https://github.com/southsala/fennec/releases";

export function AboutFennec({
  handle,
  automatic,
  onAutomaticChange,
}: {
  handle: ReturnType<typeof DialogCreateHandle>;
  automatic: boolean;
  onAutomaticChange: (value: boolean) => void;
}) {
  const { t } = useI18n();
  const { release, failed, checking, check, dismiss } = useAppUpdate(automatic);
  const available = release?.available && !checking;
  const title = available
    ? t("Fennec v{version} 可用", { version: release.version })
    : "";

  function status() {
    if (!isMyGo()) return t("更新检查仅在桌面应用中可用。");
    if (checking) return t("正在检查 Fennec 更新…");
    if (failed) return t("无法检查 Fennec 更新，请稍后重试。");
    if (available) return title;
    if (!release) return null;
    return release.version
      ? t("Fennec 已是最新版本。")
      : t("GitHub 上暂无 Fennec 正式版。");
  }

  return (
    <>
      {available && (
        <Alert role="status" variant="info" className="shrink-0 items-center">
          <ArrowUpCircle />
          <AlertTitle>{title}</AlertTitle>
          <AlertAction className="sm:row-end-2">
            <Button size="sm" variant="ghost" onClick={() => dismiss(false)}>
              {t("稍后提醒")}
            </Button>
            <DialogTrigger
              handle={handle}
              render={<Button size="sm" variant="outline" />}
            >
              {t("查看更新")}
            </DialogTrigger>
          </AlertAction>
        </Alert>
      )}
      <Dialog handle={handle}>
        <DialogPopup className="max-w-xl overflow-hidden">
          <Banner>
            <DialogTitle>Fennec</DialogTitle>
            <DialogDescription className="mt-2 text-balance">
              {t("管理 Windows、WSL、macOS 和 Linux 中的软件包与开发工具。")}
            </DialogDescription>
          </Banner>
          <DialogPanel className="flex flex-col gap-5 text-sm">
            <dl className="flex justify-between gap-3">
              {[
                [t("当前版本"), version],
                [t("作者"), "@southsala"],
                [t("许可证"), license],
              ].map(([label, v]) => (
                <div key={label}>
                  <dt className="mb-1 text-caption text-muted-foreground">
                    {label}
                  </dt>
                  <dd className="select-text font-semibold">{v}</dd>
                </div>
              ))}
            </dl>
            <div className="flex items-center justify-between gap-4 border-t pt-5">
              <div>
                <label htmlFor="check-app-updates">
                  {t("自动检查 Fennec 更新")}
                </label>
                <p
                  id="app-check-help"
                  className="mt-1 text-caption text-muted-foreground"
                >
                  {t("每天通过 GitHub 检查一次正式版，不自动安装。")}
                </p>
              </div>
              <Switch
                id="check-app-updates"
                aria-describedby="app-check-help"
                checked={automatic}
                disabled={!isMyGo()}
                onCheckedChange={onAutomaticChange}
              />
            </div>
            <div className="flex items-center justify-between gap-3">
              <div className="flex flex-col items-start gap-1">
                <p role="status" className="text-muted-foreground">
                  {status()}
                </p>
                {!release && !checking && (
                  <a
                    className="inline-flex items-center gap-1 underline-offset-4 hover:underline"
                    href={releasesUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    GitHub Releases
                    <ExternalLink className="size-3.5" aria-hidden="true" />
                  </a>
                )}
              </div>
              <Button
                variant="outline"
                loading={checking}
                disabled={!isMyGo()}
                onClick={check}
              >
                <RefreshCw data-icon="inline-start" />
                {t("检查更新")}
              </Button>
            </div>
            {available && (
              <p className="select-text whitespace-pre-wrap [overflow-wrap:anywhere]">
                {plainReleaseNotes(release.notes) ||
                  t("前往 GitHub 查看更新说明和下载文件。")}
              </p>
            )}
          </DialogPanel>
          {available && (
            <DialogFooter>
              <DialogClose
                render={<Button variant="ghost" />}
                onClick={() => dismiss(true)}
              >
                {t("跳过此版本")}
              </DialogClose>
              <DialogClose
                render={<Button variant="outline" />}
                onClick={() => dismiss(false)}
              >
                {t("稍后提醒")}
              </DialogClose>
              <a
                className={buttonVariants()}
                href={`${releasesUrl}/tag/v${release.version}`}
                target="_blank"
                rel="noopener noreferrer"
              >
                {t("在 GitHub 下载")}
                <ExternalLink data-icon="inline-end" />
              </a>
            </DialogFooter>
          )}
        </DialogPopup>
      </Dialog>
    </>
  );
}
