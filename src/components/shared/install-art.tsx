import {
  Archive,
  Braces,
  CodeXml,
  FileSearch,
  GitBranch,
  Globe,
  Package,
  Terminal,
  type LucideIcon,
} from "lucide-react";
import { Mark } from "./marks";
import fox from "@/assets/fox.svg";
import "@/styles/install.css";

export function InstallArt() {
  return (
    <div aria-hidden="true" className="install-art">
      <svg viewBox="0 0 328 116" fill="none">
        <circle cx="220" cy="66" r="54" fill="#ffb649" opacity=".12" />
        <circle cx="220" cy="66" r="44" fill="#ffb649" opacity=".23" />
        <circle
          className="dark:hidden"
          cx="220"
          cy="66"
          r="34"
          fill="#ffc56c"
        />
        <path
          className="hidden dark:block"
          fill="#ffdf9e"
          d="M245 65a24 24 0 1 1-22-31 22 22 0 0 0 22 31Z"
        />
        <g fill="#f7b048">
          <path d="m134 21 2 7 7 2-7 2-2 7-2-7-7-2 7-2zM271 36l1.5 5 5 1.5-5 1.5-1.5 5-1.5-5-5-1.5 5-1.5zM92 61l1.5 5 5 1.5-5 1.5-1.5 5-1.5-5-5-1.5 5-1.5z" />
          <circle cx="107" cy="34" r="2" />
          <circle cx="250" cy="22" r="2" />
        </g>
        <path
          d="M30 114Q70 74 108 85T197 80Q279 40 328 68V116H30Z"
          fill="var(--dune-back)"
        />
        <path
          d="M0 116Q70 100 116 81C191 54 247 111 328 87V116Z"
          fill="var(--dune)"
        />
        <path d="M75 116C205 112 232 74 328 82V116Z" fill="var(--dune-front)" />
        <g stroke="var(--plant)" strokeLinecap="round" strokeWidth="6">
          <path d="M283 95V57m0 23q12 0 12-8v-5m-12 7q-11 0-11-8v-2" />
          <path d="M119 94V74m0 12q-7 0-7-6m7 2q6 0 6-6" strokeWidth="4" />
        </g>
        <path
          d="M31 112C92 90 100 111 148 103S222 88 251 98S286 111 323 100"
          stroke="#fff1ce"
          strokeWidth="2"
          strokeLinecap="round"
          strokeDasharray="4 6"
        />
        <g transform="translate(75 44) rotate(-14)">
          <path d="m-12-5 12-6 12 6v13l-12 6-12-6z" fill="#ffb961" />
          <path d="M0 1 12-5V8L0 14Z" fill="#e97a35" />
          <path d="M0 1-12-5 0-11 12-5Z" fill="#ffdc92" />
          <path d="m-6-8 12 6v5" stroke="#fff4ce" strokeWidth="3" />
        </g>
      </svg>
      <img alt="" src={fox} draggable={false} />
    </div>
  );
}

const samples: Record<string, string[]> = {
  Homebrew: ["git", "node", "firefox"],
  mas: ["Xcode", "Pages", "Keynote"],
  WinGet: ["Firefox", "7zip", "Git"],
  Scoop: ["Git", "7zip", "nodejs"],
  Chocolatey: ["Firefox", "7zip", "Git"],
  mise: ["node", "python", "go"],
  npm: ["typescript", "eslint", "prettier"],
  pnpm: ["typescript", "eslint", "prettier"],
  Cargo: ["ripgrep", "bat", "fd-find"],
  Conda: ["python", "numpy", "pandas"],
  Composer: ["phpunit", "phpstan", "phpcs"],
  RubyGems: ["rails", "rake", "sinatra"],
  "dotnet tool": ["dotnet-ef", "dotnet-format", "reportgenerator"],
};
export function suggestions(manager: string) {
  return samples[manager] ?? ["git", "ripgrep", "curl"];
}
const artwork: Record<string, string> = {
  node: "Node.js",
  nodejs: "Node.js",
  "node.js": "Node.js",
  go: "Go",
  golang: "Go",
  python: "Python",
  python3: "Python",
  deno: "Deno",
  bun: "Bun",
  pnpm: "pnpm",
  npm: "npm",
  yarn: "Yarn",
  dotnet: ".NET SDK",
  uv: "uv",
};
const symbols: [RegExp, LucideIcon, string][] = [
  [/firefox|chrome|browser|curl|wget/, Globe, "violet"],
  [/git|branch/, GitBranch, "orange"],
  [/zip|archive|tar/, Archive, "amber"],
  [/ripgrep|search|fd-find/, FileSearch, "teal"],
  [/typescript|code|php|eslint|format/, CodeXml, "blue"],
  [/json|prettier|rails|rake/, Braces, "teal"],
  [/shell|terminal|bat|cli|dotnet/, Terminal, "violet"],
];
export function PackageArt({ id }: { id: string }) {
  const key = id.toLowerCase();
  const logo = artwork[key];
  const [, Icon, color] = symbols.find(([test]) => test.test(key)) ?? [
    null,
    Package,
    "orange",
  ];
  return (
    <span
      aria-hidden="true"
      className="install-icon"
      data-tone={logo ? "logo" : color}
    >
      {logo ? <Mark name={logo} /> : <Icon size={20} strokeWidth={1.8} />}
    </span>
  );
}
