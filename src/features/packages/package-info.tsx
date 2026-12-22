import { useI18n } from "@/i18n";
import { useState, useEffect, useSyncExternalStore } from "react";
import { buttonVariants } from "@/components/ui/button";
import { ExternalLink, type LucideIcon } from "lucide-react";
import { Packages } from "@/mygo";
import type { Item } from "./package-details";
import { CopyValue } from "@/components/shared/detail-fields";
import { createPackageInfoCache } from "./package-info-cache";

// Registry links are lookups. A matching name alone does not establish a project homepage.
function lookup(item: Item): string {
  const {
    id,
    source: { name },
  } = item;
  if (
    !id ||
    id.includes("..") ||
    id.includes("…") ||
    !/^[@a-zA-Z0-9][a-zA-Z0-9./_:@+-]*$/.test(id)
  )
    return "";
  const q = encodeURIComponent(id);
  switch (name) {
    case "npm":
    case "pnpm":
    case "Bun":
    case "Yarn":
      return "https://www.npmjs.com/package/" + id;
    case "pip":
    case "pipx":
    case "uv":
      return "https://pypi.org/project/" + q + "/";
    case "dotnet tool":
      return "https://www.nuget.org/packages/" + q;
    case "Dart Pub":
      return "https://pub.dev/packages/" + q;
    case "Cargo":
      return "https://crates.io/crates/" + q;
    case "Conda":
      return "https://anaconda.org/search?q=" + q;
    case "RubyGems":
      return "https://rubygems.org/gems/" + q;
    case "vcpkg":
      return "https://vcpkg.io/en/package/" + id.split(":")[0] + ".html";
    case "Go Modules":
      return "https://pkg.go.dev/" + id;
    case "Conan":
      return "https://conan.io/center/recipes/" + id.split("/")[0];
    case "Composer":
      return "https://packagist.org/packages/" + id;
    case "Nix":
      return "https://search.nixos.org/packages?query=" + q;
    case "asdf":
      return "https://github.com/asdf-vm/asdf-plugins/search?q=" + q;
    case "mise":
      return "https://mise.jdx.dev/registry.html#" + q;
    case "rustup":
      return "";
    case "Scoop":
      return "https://scoop.sh/#/apps?q=" + q;
    case "Chocolatey":
      return "https://community.chocolatey.org/packages/" + q;
    case "Homebrew":
      return id.startsWith("cask:")
        ? "https://formulae.brew.sh/cask/" + encodeURIComponent(id.slice(5))
        : "https://formulae.brew.sh/formula/" + q;
    case "mas":
      return /^[1-9][0-9]*$/.test(id)
        ? "https://apps.apple.com/app/id" + id
        : "";
    case "Pacman":
      return "https://archlinux.org/packages/?q=" + q;
    case "RPM":
    case "DNF":
      return "https://packages.fedoraproject.org/search?query=" + q;
    case "APT":
    case "DPKG":
      return (
        (/^ubuntu/i.test(item.source.env.name)
          ? "https://packages.ubuntu.com/search?keywords="
          : "https://packages.debian.org/search?keywords=") +
        encodeURIComponent(id.split(":")[0])
      );
    case "WinGet":
      return "https://github.com/microsoft/winget-pkgs/search?q=" + q;
    default:
      return "";
  }
}

// Share requests and metadata only within the same source installation and package version.
function detailKey(item: Item) {
  const source = item.source;
  const install = source.installs.find((i) => i.inPath) ?? source.installs[0];
  return JSON.stringify([
    source.env.id,
    source.name,
    install?.path,
    install?.target,
    install?.version,
    item.id,
    item.version,
    item.location,
    item.reason,
    item.license,
  ]);
}
const infoCache = createPackageInfoCache();
export function useKnownInfo(item?: Item) {
  const key = item ? detailKey(item) : "";
  return useSyncExternalStore(
    (notify) => infoCache.subscribe(key, notify),
    () => infoCache.get(key),
  );
}
function localItem(item: Item) {
  return (
    ["npm", "pnpm", "pip", "Yarn", "Bun"].includes(item.source.name) &&
    !!item.reason &&
    !item.update &&
    !item.remove
  );
}
function canQuery(item: Item) {
  // Local JS packages may have private names that must stay off the registry.
  return !localItem(item) || item.source.name === "pip";
}
function fetchInfo(item: Item) {
  const key = detailKey(item);
  const { env, name } = item.source;
  return infoCache.refresh(
    key,
    () => Packages.cachedInfo(env.id, key),
    () => Packages.info(env.id, name, item.id, item.version, key),
  );
}
export function scheduleLicense(item: Item) {
  if (item.license || !canQuery(item) || infoCache.get(detailKey(item))) return;
  const timer = setTimeout(() => {
    if (infoCache.busy() < 2 && !infoCache.get(detailKey(item)))
      void fetchInfo(item).catch(() => {});
  }, 550);
  return () => clearTimeout(timer);
}
export function usePackageInfo(item?: Item) {
  const info = useKnownInfo(item);
  const [result, setResult] = useState<{ item: Item; failed: boolean }>();
  const query = item && canQuery(item) ? item : undefined;
  useEffect(() => {
    setResult(undefined);
    if (!query) return;
    let active = true;
    const finish = (failed: boolean) => {
      if (active) setResult({ item: query, failed });
    };
    void fetchInfo(query).then(
      () => finish(false),
      () => finish(true),
    );
    return () => {
      active = false;
    };
  }, [query]);
  return {
    info,
    failed: !!result && result.item === query && result.failed,
    loading: !!query && result?.item !== query && !info,
    page: item && !localItem(item) ? lookup(item) : "",
  };
}

type Link = { label: string; short: string; url?: string; icon: LucideIcon };
function safeAddress(value?: string) {
  if (!value || !URL.canParse(value)) return;
  const url = new URL(value);
  if (
    ["https:", "http:"].includes(url.protocol) &&
    !url.username &&
    !url.password
  )
    return url;
}

export function PackageLinks({
  links,
  addresses,
}: {
  links: Link[];
  addresses?: boolean;
}) {
  const { t } = useI18n();
  const available = links.map((link) => ({
    ...link,
    address: safeAddress(link.url),
  }));
  if (!available.some((link) => link.address)) return null;
  if (addresses)
    return (
      <dl className="package-source-info">
        {available.map(
          ({ label, address }) =>
            address && (
              <div key={label}>
                <dt>{label}</dt>
                <dd>
                  <a
                    href={address.href}
                    title={address.href}
                    className="flex min-w-0 items-center gap-1 hover:underline"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <span className="min-w-0 wrap-anywhere">
                      {address.href}
                    </span>
                    <ExternalLink className="size-3.5 shrink-0" />
                  </a>
                  <CopyValue label={label} value={address.href} />
                </dd>
              </div>
            ),
        )}
      </dl>
    );
  const seen = new Set<string>();
  const actions = available.filter(({ address }) => {
    if (!address || seen.has(address.href)) return false;
    seen.add(address.href);
    return true;
  });
  if (!actions.length) return null;
  return (
    <div
      role="group"
      aria-label={t("相关链接")}
      className="flex w-fit max-w-full flex-wrap items-center justify-start gap-2"
    >
      {actions.map(
        ({ label, short, address, icon: Icon }) =>
          address && (
            <a
              key={label}
              className={buttonVariants({
                variant: "outline",
                size: "sm",
                className: "w-fit flex-none",
              })}
              title={address.href}
              aria-label={label + " · " + address.host}
              href={address.href}
              target="_blank"
              rel="noopener noreferrer"
            >
              <Icon data-icon="inline-start" />
              {short}
            </a>
          ),
      )}
    </div>
  );
}
