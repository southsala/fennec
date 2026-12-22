import { useI18n } from "@/i18n";
import { DialogHeader, DialogTitle, DialogPanel } from "@/components/ui/dialog";
import { useState } from "react";
import { StateArt } from "@/components/shared/visuals";
import {
  ArrowRight,
  Package,
  Search,
  Route,
  FolderTree,
  CircleCheck,
  CircleDashed,
} from "lucide-react";
import { CopyValue } from "@/components/shared/detail-fields";
import type { Tool } from "@/mygo";
import { diagnosis, canSearch, type Row } from "./management";
import { Mark, SystemMark } from "@/components/shared/marks";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";

import {
  InputGroup,
  InputGroupInput,
  InputGroupAddon,
} from "@/components/ui/input-group";

const labels: Record<string, string> = {
  managed: "已接入",
  unmanaged: "未设置",
  ok: "正常",
  conflict: "冲突",
  error: "异常",
};
export function Status({ status }: { status: string }) {
  const { t, msg } = useI18n();
  if (status === "unmanaged")
    return (
      <Badge variant="secondary" className="state">
        {t("未设置")}
      </Badge>
    );
  return (
    <Badge
      variant={
        status === "ok" ? "success" : status === "error" ? "error" : "warning"
      }
      className="state"
    >
      <i />
      {msg(labels[status])}
    </Badge>
  );
}
type ManagementProps = {
  row: Row;
  onManage: (key: string, enabled: boolean) => void;
};

export function ManagementSwitch({ row, onManage }: ManagementProps) {
  const { t } = useI18n();
  return (
    <Switch
      checked={row.managed}
      aria-label={t("接入 {env} 的 {name}", {
        env: row.env.name,
        name: row.name,
      })}
      title={row.managed ? t("取消接入") : t("接入")}
      onCheckedChange={(enabled) => onManage(row.key, enabled)}
    />
  );
}

function DetailLine({ label, value }: { label: string; value: string }) {
  if (!value) return null;
  return (
    <div>
      <dt>{label}</dt>
      <dd>
        <code>{value}</code>
        <CopyValue label={label} value={value} />
      </dd>
    </div>
  );
}

export function InstallChannel({
  row,
  channel,
}: {
  row: Row;
  channel: string[];
}) {
  const { t } = useI18n();
  const label = channel
    .map((name) =>
      name === "系统包" ? t("{env} 系统包", { env: row.env.name }) : name,
    )
    .join(" → ");
  return (
    <span
      className="install-channel flex min-w-0 flex-wrap items-center gap-2 font-medium"
      title={t("安装渠道") + " · " + label}
    >
      {channel.map((name, index) => (
        <span key={name} className="inline-flex items-center gap-2">
          {index > 0 && (
            <ArrowRight aria-hidden className="size-4 text-muted-foreground" />
          )}
          {name === "系统包" ? (
            <>
              <SystemMark
                env={row.env}
                fallback={<Package aria-hidden className="size-4" />}
              />
              {t("{env} 系统包", { env: row.env.name })}
            </>
          ) : (
            <>
              <Mark name={name} />
              {name}
            </>
          )}
        </span>
      ))}
    </span>
  );
}

export function Details({
  row,
  checking,
  onRecheck,
}: {
  row: Row;
  checking: string | null;
  onRecheck: (row: Row) => void;
}) {
  const { t, msg } = useI18n();
  const issue = diagnosis(row);
  const multiple = row.installs.length > 1;
  const preferred = row.installs.find((item) => item.inPath);
  return (
    <>
      <div className="manager-overview">
        <Status status={row.status} />
        <span>{msg(row.packageScope || row.category)}</span>
        <span className="flex items-center gap-1.5">
          <SystemMark env={row.env} />
          {row.env.name}
        </span>
        {canSearch(row) ? (
          <span className="text-success-foreground">{t("可搜索安装")}</span>
        ) : !row.supportsPackages ? (
          <span>{t("仅检测")}</span>
        ) : null}
      </div>
      {row.managed && issue && (
        <dl className="manager-fields">
          <div>
            <dt>{t("检测提示")}</dt>
            <dd>
              <div className="min-w-0 space-y-1">
                <p className="font-medium text-warning-foreground">
                  {msg(issue.reason)}
                </p>
                {row.issues.map((message) => (
                  <p key={message}>{msg(message)}</p>
                ))}
                <p>{msg(issue.advice)}</p>
              </div>
              <Button
                variant="outline"
                size="sm"
                disabled={!!checking}
                onClick={() => onRecheck(row)}
              >
                {checking === row.key ? t("检测中…") : t("重新检测")}
              </Button>
            </dd>
          </div>
        </dl>
      )}
      {multiple && (
        <div className="path-heading">
          <Route size={16} />
          {t("安装路径与优先级")}
        </div>
      )}
      {row.installs.map((item) => (
        <dl
          className={multiple ? "manager-fields path-node" : "manager-fields"}
          data-preferred={item === preferred}
          key={item.path}
        >
          {multiple && (
            <div className="manager-install-heading">
              <dt>
                {!item.inPath
                  ? t("未加入环境变量")
                  : item === preferred
                    ? t("优先使用")
                    : t("备用位置")}
              </dt>
              <dd>
                {item === preferred ? (
                  <CircleCheck size={16} className="text-success-foreground" />
                ) : item.inPath ? (
                  <FolderTree size={16} />
                ) : (
                  <CircleDashed size={16} />
                )}
                {item.version}
              </dd>
            </div>
          )}
          {row.managed && item.problem && (
            <div>
              <dt>{t("异常原因")}</dt>
              <dd className="text-destructive-foreground">
                {msg(item.problem)}
              </dd>
            </div>
          )}
          {!!item.channel?.length && (
            <div>
              <dt>{t("安装渠道")}</dt>
              <dd>
                <InstallChannel row={row} channel={item.channel} />
              </dd>
            </div>
          )}
          <DetailLine label={t("命令路径")} value={item.path} />
          {item.target && item.target !== item.path && (
            <DetailLine label={t("实际路径")} value={item.target} />
          )}
          {issue?.retry && (item.problem || !item.version || !multiple) && (
            <DetailLine
              label={t("检测命令")}
              value={['"' + item.path + '"', item.arguments]
                .filter(Boolean)
                .join(" ")}
            />
          )}
        </dl>
      ))}
    </>
  );
}
export function SupportedTools({
  tools,
  rows,
}: {
  tools: Tool[];
  rows: Row[];
}) {
  const { t, msg } = useI18n();
  const [query, setQuery] = useState("");
  const matches = tools.filter((t) =>
    [t.name, t.category, msg(t.category), t.commands].some((v) =>
      v.toLowerCase().includes(query.trim().toLowerCase()),
    ),
  );
  return (
    <>
      <DialogHeader>
        <DialogTitle>
          {t("支持的工具")}{" "}
          <span className="text-base font-normal text-muted-foreground">
            {matches.length} / {tools.length}
          </span>
        </DialogTitle>
      </DialogHeader>
      <DialogPanel>
        <InputGroup>
          <InputGroupAddon>
            <Search />
          </InputGroupAddon>
          <InputGroupInput
            placeholder={t("搜索名称、类别或命令")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </InputGroup>
        {[...new Set(matches.map((tool) => tool.category))].map((category) => (
          <section key={category} className="tool-category">
            <h3>{msg(category)}</h3>
            <ul>
              {matches
                .filter((tool) => tool.category === category)
                .map((tool) => {
                  const detected = rows.filter((row) => row.name === tool.name);
                  const connected = detected.filter(
                    (row) => row.managed,
                  ).length;
                  return (
                    <li
                      key={tool.name}
                      title={
                        detected.map((r) => r.env.name).join(" · ") ||
                        tool.commands
                      }
                    >
                      <Mark name={tool.name} />
                      <div className="min-w-0">
                        <strong className="block truncate font-medium">
                          {tool.name}
                        </strong>
                        <span
                          className={
                            connected
                              ? "text-success-foreground"
                              : "text-muted-foreground"
                          }
                        >
                          {connected
                            ? t("已接入 {count}", { count: connected })
                            : detected.length
                              ? t("已检测")
                              : t("未检测到")}
                        </span>
                      </div>
                    </li>
                  );
                })}
            </ul>
          </section>
        ))}
        {!matches.length && (
          <div className="py-5 text-center text-muted-foreground">
            <StateArt kind="search" />
            {t("没有匹配的工具")}
          </div>
        )}
      </DialogPanel>
    </>
  );
}
