package scan

import (
	"errors"
	"strconv"
	"strings"
)

// Native Linux and WSL share a shell protocol. Preserve the catalog index
// even for unavailable tools, since the shell reports matches by index.
func linuxDiscoveryArgs(env Environment) []string {
	args := []string{linuxDiscover, "fennec"}
	for _, t := range Catalog {
		aliases := t.Commands
		if !t.available(env) {
			aliases = ""
		}
		args = append(args, aliases)
	}
	return args
}

// Pass paths as positional arguments, never interpolate them into shell code.
func linuxCommandArgs(path string, args []string, online bool) []string {
	script := linuxProbe
	if online {
		script = linuxUpdate
	}
	return append([]string{script, "fennec", path}, args...)
}

const linuxUpdate = `
export NO_COLOR=1 MISE_NOT_FOUND_AUTO_INSTALL=0 GIT_TERMINAL_PROMPT=0 npm_config_update_notifier=false PIP_NO_INPUT=1
export PATH="${1%/*}:$PATH"
if [ "${1##*/}" = pnpm ] && [ "$2" = self-update ]; then
  cd / || exit 1
  if [ -e /package.json ] || [ -e /pnpm-workspace.yaml ]; then
    echo '无法排除项目版本锁定，已取消 pnpm 更新' >&2
    exit 1
  fi
fi
if command -v timeout >/dev/null; then exec timeout -k 3 290 "$@"; fi
exec "$@"`

const linuxProbe = `
export NO_COLOR=1 COREPACK_ENABLE_NETWORK=0 COREPACK_ENABLE_PROJECT_SPEC=0 DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 MISE_OFFLINE=1 MISE_NOT_FOUND_AUTO_INSTALL=0 npm_config_update_notifier=false YARN_ENABLE_NETWORK=0 HOMEBREW_NO_AUTO_UPDATE=1
PATH="${1%/*}:$PATH"
if command -v timeout >/dev/null; then exec timeout -k 1 8 "$@"; fi
exec "$@"`

// NUL framing preserves whitespace, colons and line breaks in installation paths.
const linuxDiscover = `
export MISE_OFFLINE=1 MISE_NOT_FOUND_AUTO_INSTALL=0
printf '\000FENNEC\000'
visit() {
 d=$1; origin=$2; shift 2
 case "$d" in /mnt/[a-z]/*|/mnt/[A-Z]/*) return;; /*) ;; *) return;; esac
 [ -d "$d" ] || return
 case "$seen" in *":$d:"*) return;; esac
 seen="$seen$d:"
 k=0
 for aliases do
  case "$aliases" in "pip pip3") pip_index=$k;; esac
  for name in $aliases; do
   p="$d/$name"
   [ -f "$p" ] && [ -x "$p" ] || continue
   case "$name" in pip|pip3) found_pip=1;; esac
   target=$p
   case "$d" in */mise/shims) target=$(mise which "$name" 2>/dev/null) || target=$p;; esac
   real=$(readlink -f "$target" 2>/dev/null) || real=$target
   deb=0
   case "$real" in
    /usr/bin/*|/usr/sbin/*|/usr/lib/*|/usr/share/*)
     if [ -x /usr/bin/dpkg-query ] && [ -x /usr/bin/apt ] && /usr/bin/dpkg-query -S "$real" >/dev/null 2>&1; then deb=1; fi;;
   esac
   printf '%s\000%s\000%s\000%s\000%s\000' "$k" "$origin" "$p" "$real" "$deb"
   break
  done
  k=$((k+1))
 done
}
seen=:; found_pip=0
rest="$PATH:"
while [ -n "$rest" ]; do
 dir=${rest%%:*}
 rest=${rest#*:}
 visit "$dir" 1 "$@"
done
for dir in /usr/local/bin /usr/bin /bin /usr/sbin /sbin /snap/bin /home/linuxbrew/.linuxbrew/bin /nix/var/nix/profiles/default/bin /opt/*/bin "$HOME"/.local/bin "$HOME"/.cargo/bin "$HOME"/.bun/bin "$HOME"/.deno/bin "$HOME"/.dotnet "$HOME"/.nix-profile/bin "$HOME"/.local/share/pnpm "$HOME"/.nvm/versions/node/*/bin "$HOME"/.pyenv/versions/*/bin "$HOME"/.volta/bin "$HOME"/.local/share/mise/shims "$HOME"/.local/share/mise/installs/*/*/bin "$HOME"/.local/share/mise/installs/*/* "$HOME"/.local/share/mise/installs/uv/*/* "$HOME"/miniconda3/bin "$HOME"/anaconda3/bin "$HOME"/vcpkg /usr/local/go/bin /usr/lib/go-*/bin; do
 visit "$dir" 0 "$@"
done
if [ "$found_pip" = 0 ] && [ -n "$pip_index" ]; then
 py=$(command -v python3 || command -v python)
 case "$py" in
  /*) if "$py" -I -B -c 'import importlib.util,sys; sys.exit(importlib.util.find_spec("pip") is None)' </dev/null >/dev/null 2>&1; then
   printf '%s\0001\000%s\000%s\000%s\000' "$pip_index" "$py" "$py" 0
  fi;;
 esac
fi
printf 'END\000'
`

func parseLinux(raw string) ([]candidate, error) {
	_, data, ok := strings.Cut(raw, "\x00FENNEC\x00")
	var found []candidate
	for ok {
		if strings.HasPrefix(data, "END\x00") {
			return found, nil
		}
		fields := strings.SplitN(data, "\x00", 6)
		if len(fields) < 6 || (fields[4] != "0" && fields[4] != "1") {
			break
		}
		k, err := strconv.Atoi(fields[0])
		if err != nil || k < 0 || k >= len(Catalog) || !strings.HasPrefix(fields[2], "/") {
			break
		}
		found = append(found, candidate{tool: k, path: fields[2], canonical: fields[3], onPath: fields[1] == "1", debPackage: fields[4] == "1"})
		data = fields[5]
	}
	return nil, errors.New("Linux 返回的路径信息不完整。")
}
