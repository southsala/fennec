import {
  Check,
  CloudOff,
  PackageOpen,
  Plug,
  Radar,
  Search,
  CircleCheck,
} from "lucide-react";
import desert from "@/assets/desert.svg";
import fox from "@/assets/fox.svg";
import { InstallArt } from "./install-art";
import { Mark } from "./marks";
import type { ReactNode } from "react";

export function Banner({
  children,
  logos = [],
}: {
  children: ReactNode;
  logos?: string[];
}) {
  return (
    <div className="fox-banner">
      <div>{children}</div>
      <InstallArt />
      {logos.slice(0, 2).map((name, i) => (
        <span key={name} className={"floating-logo logo-" + i}>
          <Mark name={name} />
        </span>
      ))}
    </div>
  );
}
const states = {
  search: Search,
  offline: CloudOff,
  empty: PackageOpen,
  setup: Plug,
  scan: Radar,
  success: CircleCheck,
};
export function StateArt({ kind }: { kind: keyof typeof states }) {
  const Icon = states[kind];
  return (
    <div className="state-art" data-kind={kind} aria-hidden="true">
      <img src={kind === "success" || kind === "empty" ? fox : desert} alt="" />
      <span>
        <Icon size={23} />
      </span>
    </div>
  );
}
function MiniWindow({
  dark = false,
  split = false,
}: {
  dark?: boolean;
  split?: boolean;
}) {
  return (
    <span
      className={
        "theme-window" + (dark ? " night" : "") + (split ? " split" : "")
      }
    >
      <img src={desert} alt="" />
      <svg viewBox="0 0 216 90" fill="none">
        <rect
          x="47"
          y="15"
          width="123"
          height="82"
          rx="9"
          fill={dark ? "#454858" : "#fff"}
          stroke={dark ? "#606577" : "#daddea"}
        />
        <path d="M80 15V92" stroke={dark ? "#5d6276" : "#e7e9ef"} />
        <g strokeLinecap="round">
          <path
            d="M56 42H70M56 52H67M56 62H69M103 49H151M103 62H136M103 75H144"
            stroke={dark ? "#858da6" : "#d5dbea"}
            strokeWidth="4"
          />
          <path
            d="M92 31H124"
            stroke={dark ? "#f8f9ff" : "#454858"}
            strokeWidth="5"
          />
        </g>
        <g fill="#f28841">
          <rect x="54" y="24" width="10" height="9" rx="3" />
          <circle cx="92" cy="49" r="3" />
        </g>
        <circle cx="92" cy="62" r="3" fill="#4bb699" />
        <circle cx="92" cy="75" r="3" fill="#8a87d5" />
      </svg>
    </span>
  );
}
export function ThemeOption({
  name,
  selected,
  children,
  onSelect,
}: {
  name: string;
  selected: boolean;
  children: ReactNode;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      className="theme-choice"
      aria-pressed={selected}
      onClick={onSelect}
    >
      <span className="theme-sample" aria-hidden>
        <MiniWindow dark={name === "dark"} />
        {name === "system" && <MiniWindow dark split />}
      </span>
      <span className="theme-name">
        {children}
        <span>{selected && <Check size={13} strokeWidth={3} />}</span>
      </span>
    </button>
  );
}
