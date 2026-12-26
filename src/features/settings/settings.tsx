import { version, license } from "../../../mygo.json";
import { useI18n } from "@/i18n";
import { ThemeOption, Banner } from "@/components/shared/visuals";
import {
  ChevronDown,
  Monitor,
  Moon,
  Sun,
  PanelBottom,
  Power,
  EyeOff,
  Bell,
  Clock3,
  Languages,
  Terminal,
  RefreshCw,
  Info,
  Boxes,
  ChevronRight,
} from "lucide-react";
import { useRef } from "react";
import type { Row } from "@/features/managers/management";
import { Button } from "@/components/ui/button";
import {
  Menu,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
  MenuTrigger,
} from "@/components/ui/menu";
import { Switch } from "@/components/ui/switch";
import {
  Dialog,
  DialogPopup,
  DialogTrigger,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import { SupportedTools } from "@/features/managers/details";
import type { Tool } from "@/mygo";
import type { RunSettings, useDesktop } from "@/hooks/use-desktop";
import { languages, type Preferences } from "./preferences";

type DesktopControls = ReturnType<typeof useDesktop>;

function RunBehavior({
  settings,
  change,
  saving,
  includeWSL,
  onWSLChange,
}: DesktopControls & {
  includeWSL: boolean;
  onWSLChange: (value: boolean) => void;
}) {
  const { t } = useI18n();
  const previous = useRef(6);
  const wsl = (
    <div className="settings-row">
      <span className="visual-icon" data-color="login">
        <Terminal />
      </span>
      <div>
        <label htmlFor="scan-wsl">{t("支持 WSL")}</label>
        <p id="wsl-scope">
          {t("在前台扫描 WSL 中的包管理器和已安装的软件包。")}
        </p>
      </div>
      <Switch
        id="scan-wsl"
        aria-describedby="wsl-scope"
        checked={includeWSL}
        onCheckedChange={onWSLChange}
      />
    </div>
  );
  const scanSection = (
    background?: React.ReactNode,
    summary?: React.ReactNode,
  ) => (
    <section>
      <h2>{t("扫描")}</h2>
      <div className="package-card">
        {wsl}
        {background}
      </div>
      {summary}
    </section>
  );
  if (!settings) return scanSection();
  const icons = {
    tray: PanelBottom,
    login: Power,
    startHidden: EyeOff,
    notify: Bell,
  };
  const enabled = settings.tray && settings.hours > 0;
  function interval(hours: number) {
    if (!hours) return t("不检查");
    return hours === 1 ? t("每小时") : t("每 {hours} 小时", { hours });
  }
  const toggle = (
    key: Exclude<keyof RunSettings, "hours">,
    label: string,
    hint?: string,
  ) => {
    const Icon = icons[key];
    return (
      <div className="settings-row">
        <span className="visual-icon" data-color={key}>
          <Icon />
        </span>
        <div>
          <label htmlFor={"run-" + key}>{label}</label>
          {hint && <p id={"run-help-" + key}>{hint}</p>}
        </div>
        <Switch
          id={"run-" + key}
          aria-label={label}
          aria-describedby={hint ? "run-help-" + key : undefined}
          checked={settings[key]}
          disabled={saving}
          onCheckedChange={(checked) => void change({ [key]: checked })}
        />
      </div>
    );
  };
  return (
    <>
      <section>
        <h2>{t("启动")}</h2>
        <div className="package-card">
          {toggle("login", t("开机自动启动"))}
          {toggle(
            "tray",
            t("关闭窗口时最小化到系统托盘"),
            t("安装和更新会继续运行。右键单击托盘图标可退出 Fennec。"),
          )}
          {settings.tray &&
            toggle(
              "startHidden",
              t("启动时隐藏主窗口"),
              t("单击托盘图标或再次启动 Fennec 可打开窗口。"),
            )}
        </div>
      </section>
      {scanSection(
        <>
          <div className="settings-row">
            <span className="visual-icon">
              <RefreshCw />
            </span>
            <div>
              <label htmlFor="run-background">{t("后台检查软件包更新")}</label>
              <p id="background-scope">
                {settings.tray
                  ? t(
                      "仅检查已接入的 Windows 来源，不启动 WSL，也不会自动安装。",
                    )
                  : t("开启系统托盘后可在后台检查。")}
              </p>
            </div>
            <Switch
              id="run-background"
              aria-label={t("后台检查软件包更新")}
              aria-describedby="background-scope"
              checked={enabled}
              disabled={saving || !settings.tray}
              onCheckedChange={(on) => {
                if (!on) previous.current = settings.hours;
                void change({ hours: on ? previous.current : 0 });
              }}
            />
          </div>
          {enabled && (
            <div className="background-nest">
              <div className="settings-row">
                <span className="inline-flex items-center gap-2">
                  <Clock3 size={16} />
                  {t("后台检查间隔")}
                </span>
                <div
                  className="inventory-tabs"
                  role="group"
                  aria-label={t("后台检查间隔")}
                >
                  {[1, 6, 12, 24].map((h) => (
                    <Button
                      size="sm"
                      key={h}
                      disabled={saving}
                      variant="ghost"
                      aria-pressed={settings.hours === h}
                      onClick={() => void change({ hours: h })}
                    >
                      {t("{hours} 小时", { hours: h })}
                    </Button>
                  ))}
                </div>
              </div>
              {toggle("notify", t("发现更新时发送系统通知"))}
            </div>
          )}
        </>,
        <p
          className="mt-2 flex items-center gap-2 px-1 text-caption text-muted-foreground"
          role="status"
        >
          <Info size={15} />
          {enabled
            ? t(
                settings.notify
                  ? "{interval}检查一次，发现更新时发送通知。"
                  : "{interval}检查一次，不发送通知。",
                { interval: interval(settings.hours) },
              )
            : t("仅在前台检查更新。")}
        </p>,
      )}
    </>
  );
}

export function SettingsPage({
  desktop,
  prefs,
  change,
  windows,
  tools,
  rows,
}: {
  desktop: DesktopControls;
  prefs: Preferences;
  change: (patch: Partial<Preferences>) => void;
  windows: boolean;
  tools: Tool[];
  rows: Row[];
}) {
  const { t } = useI18n();
  const languageNames = { system: t("跟随系统"), ...languages };
  return (
    <div className="settings-scroll">
      <section>
        <h2>{t("外观")}</h2>
        <div className="theme-grid" role="group" aria-label={t("主题")}>
          {(
            [
              ["system", Monitor, "跟随系统"],
              ["light", Sun, "浅色"],
              ["dark", Moon, "深色"],
            ] as const
          ).map(([name, Icon, label]) => (
            <ThemeOption
              key={name}
              name={name}
              selected={prefs.theme === name}
              onSelect={() => change({ theme: name })}
            >
              <Icon size={16} />
              {t(label)}
            </ThemeOption>
          ))}
        </div>
        <div className="package-card">
          <div className="settings-row">
            <span className="visual-icon" data-color="tray">
              <Languages />
            </span>
            <label id="language-label" htmlFor="interface-language">
              {t("语言")}
            </label>
            <Menu>
              <MenuTrigger
                id="interface-language"
                aria-labelledby="language-label language-value"
                render={
                  <Button variant="outline" className="w-44 justify-between" />
                }
              >
                <span id="language-value">{languageNames[prefs.language]}</span>
                <ChevronDown
                  aria-hidden="true"
                  className="text-muted-foreground"
                />
              </MenuTrigger>
              <MenuPopup
                align="end"
                className="w-[var(--anchor-width)]"
                aria-label={t("语言")}
              >
                <MenuRadioGroup
                  value={prefs.language}
                  onValueChange={(language: Preferences["language"]) =>
                    change({ language })
                  }
                >
                  {Object.entries(languageNames).map(([code, name]) => (
                    <MenuRadioItem
                      key={code}
                      value={code}
                      lang={code === "system" ? undefined : code}
                      closeOnClick
                    >
                      {name}
                    </MenuRadioItem>
                  ))}
                </MenuRadioGroup>
              </MenuPopup>
            </Menu>
          </div>
        </div>
      </section>
      {windows && (
        <RunBehavior
          {...desktop}
          includeWSL={prefs.includeWSL}
          onWSLChange={(includeWSL) => change({ includeWSL })}
        />
      )}
      <footer className="package-card shrink-0">
        <Dialog>
          <DialogTrigger className="settings-row hover:bg-muted">
            <span className="visual-icon" data-color="tray">
              <Boxes />
            </span>
            {t("查看支持的包管理工具")}
            <span className="ml-auto text-muted-foreground">
              {tools.length}
            </span>
            <ChevronRight size={16} />
          </DialogTrigger>
          <DialogPopup className="max-w-2xl" bottomStickOnMobile={false}>
            <SupportedTools tools={tools} rows={rows} />
          </DialogPopup>
        </Dialog>
        <Dialog>
          <DialogTrigger className="settings-row hover:bg-muted">
            <span className="visual-icon">
              <Info />
            </span>
            {t("关于 Fennec")}
            <span className="ml-auto text-muted-foreground">v{version}</span>
            <ChevronRight size={16} />
          </DialogTrigger>
          <DialogPopup className="max-w-lg overflow-hidden">
            <Banner>
              <DialogTitle>Fennec</DialogTitle>
              <DialogDescription className="mt-2 text-balance">
                {t("管理 Windows、WSL、macOS 和 Linux 中的软件包与开发工具。")}
              </DialogDescription>
            </Banner>
            <div className="flex justify-between gap-3 p-6 text-sm">
              {[
                [t("当前版本"), version],
                [t("作者"), "@southsala"],
                [t("许可证"), license],
              ].map(([label, v]) => (
                <div key={label}>
                  <p className="mb-1 text-caption text-muted-foreground">
                    {label}
                  </p>
                  <strong className="select-text">{v}</strong>
                </div>
              ))}
            </div>
          </DialogPopup>
        </Dialog>
      </footer>
    </div>
  );
}
