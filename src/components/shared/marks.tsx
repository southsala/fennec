import { Badge } from "@/components/ui/badge";
import type { Environment } from "@/mygo";
import { managers, systems, runtimes } from "@/assets/logos.json";

type Artwork = { file: string; dark?: string };
const tools: Record<string, Artwork | { wordmark: string }> = {
  ...managers,
  ...runtimes,
  Python: managers.pip,
  Go: managers["Go Modules"],
  ".NET SDK": managers["dotnet tool"],
  "App Installer": systems.windows,
};
const distros: Record<string, Artwork> = systems;

// The name next to the mark provides its accessible label.
export function Mark({ name }: { name: string }) {
  const art = tools[name];
  if (!art) return null;
  if ("wordmark" in art) {
    return (
      <span className="mark" data-name={name} aria-hidden>
        {art.wordmark}
      </span>
    );
  }
  return (
    <span className="mark" data-name={name} aria-hidden>
      <img
        className={art.dark ? "light-art" : undefined}
        src={"/logos/" + art.file}
        alt=""
        draggable={false}
      />
      {art.dark && (
        <img
          className="dark-art"
          src={"/logos/" + art.dark}
          alt=""
          draggable={false}
        />
      )}
    </span>
  );
}

export function WslBadge({ compact = false }: { compact?: boolean }) {
  return (
    <Badge
      variant="outline"
      size="default"
      className="wsl-label self-center shrink-0"
    >
      {compact ? "W" : "WSL"}
    </Badge>
  );
}

export function EnvironmentName({ env }: { env: Environment }) {
  return (
    <span
      className="inline-flex min-w-0 max-w-full items-center gap-1.5 align-middle"
      title={env.name}
    >
      <span className="truncate">{env.name}</span>
      {env.wsl && <WslBadge />}
    </span>
  );
}

export function SystemMark({
  env,
  fallback = null,
}: {
  env: Environment;
  fallback?: React.ReactNode;
}) {
  if (!env.wsl && env.name !== "Windows") return fallback;
  const distro = /^(ubuntu|debian|fedora|arch)(?:linux)?(?:[-_. ]|$)/i.exec(
    env.name,
  );
  const key = env.wsl ? distro?.[1].toLowerCase() : "windows";
  if (!key || !distros[key]) return fallback;
  return (
    <img
      className="system-mark"
      src={"/logos/" + distros[key].file}
      alt=""
      draggable={false}
    />
  );
}
