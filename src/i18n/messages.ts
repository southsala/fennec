import { english } from "./en";

// The scanner also serves the CLI. Match only known Fennec messages and
// preserve variable portions such as paths, command output and versions.
const prefixes = [
  "已更新至 ",
  "已安装 · ",
  "移出 GOBIN 并备份 · ",
  "已移出 GOBIN，备份位置为 ",
  "命令已完成，列表版本未变 · ",
] as const;
const nested = [
  "检查失败，",
  "无法读取本机环境。",
  "已取消更新，安装位置、版本或更新源已变化，请重新检查。",
] as const;
const patterns: [RegExp, string][] = [
  [/^发现 (\d+) 个安装位置$/, "$1 installations detected"],
  [/^发现 (\d+) 个不同的安装位置。$/, "Distinct installation locations · $1"],
  [
    /^(\d+) 个位置未通过版本或可用性检查。$/,
    "Locations that failed version or availability checks · $1",
  ],
  [
    /^在 (.+) 中确认下方的安装路径，将需要的命令所在目录加入该发行版的 PATH，再重新检测。$/,
    "Check the installation path below in $1. Add the command directory to the distribution’s PATH and check again.",
  ],
  [
    /^检测到多处安装，仅显示 PATH 首选版本 (.+) 的软件包$/,
    "Multiple installations detected. Showing packages for the first version on PATH ($1) only.",
  ],
  [/^版本源返回 HTTP (\d+)$/, "Version source returned HTTP $1"],
  [
    /^读取失败，请检查 (.+)（(.+)）$/s,
    "Could not read packages. Check $1 ($2)",
  ],
  [
    /^命令结束后检测到 (.*)，未确认已更新到 (.*)。请检查安装路径或重新打开应用$/,
    "Detected $1 after the command finished. Could not confirm the update to $2. Check the installation path or reopen Fennec.",
  ],
  [/^Rust (.+) 工具链$/, "Rust $1 toolchain"],
  [
    /^本地 Go 模块缓存中的许可证文件（(.+)）$/,
    "License file in the local Go module cache ($1)",
  ],
  [
    /^许可证文件为 GNU GPL 第 (\d+) 版。是否允许后续版本取决于项目授权声明。$/,
    "GNU GPL version $1. Check the project’s license statement to see if later versions are permitted.",
  ],
];
export function translateMessage(value: string): string {
  if (Object.hasOwn(english, value))
    return english[value as keyof typeof english];
  if (!/[\p{Script=Han}]/u.test(value)) return value;
  if (value.startsWith("Error: "))
    return "Error: " + translateMessage(value.slice(7));
  for (const key of prefixes)
    if (value.startsWith(key)) return english[key] + value.slice(key.length);
  for (const key of nested)
    if (value.startsWith(key))
      return (
        english[key].trimEnd() + " " + translateMessage(value.slice(key.length))
      );
  const suffix = "。声明的许可证均列入 SPDX 的 OSI 认可清单。";
  if (value.endsWith(suffix))
    return (
      value.slice(0, -suffix.length).replaceAll("、", ", ") +
      ". All declared licenses are on the SPDX list of OSI-approved licenses."
    );
  for (const [pattern, replacement] of patterns)
    if (pattern.test(value)) return value.replace(pattern, replacement);
  return value;
}
