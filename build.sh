#!/usr/bin/env bash
# iBackup 的构建脚本。
#
#   ./build.sh build [目标]                打包构建,完成后打开产物目录
#   ./build.sh version patch|minor|major   升级 mygo.json 里的版本号
#   ./build.sh version X.Y.Z                把版本号设成这个
#   ./build.sh dev                         开发模式:改动后界面自动刷新
#   ./build.sh test                        测试与静态检查
#
# build 的目标可以是 mac、windows、linux、all(默认,三个都打),或 mygo 的
# 写法,如 windows/arm64、darwin/universal,多个用逗号分开。目标后面的参数
# 原样交给 mygo build,如 -upload:带着更新签名把产物传到 GitHub 的草稿
# Release,装出去的应用才能在线升级。它需要 MYGO_UPDATER_PRIVATE_KEY 环境变量
# (mygo keygen 生成的 mygo-update.key 的内容)。
#
# 在任何系统上都能打出全部平台的包。签名和 dmg 需要 macOS;Windows 的
# 安装包(setup .exe)需要 NSIS,没装就只生成 iBackup.exe。

set -euo pipefail
cd "$(dirname "$0")"

readonly CONFIG=mygo.json
readonly OUT=build

# current_version 是 mygo.json 里的版本号。
current_version() {
	local found
	found="$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]*)".*/\1/p' "$CONFIG")"
	echo "${found%%$'\n'*}"
}

# set_version 把版本号写进 mygo.json,其余原样保留。
set_version() {
	sed -i.bak -E "s/^([[:space:]]*\"version\":[[:space:]]*\")[^\"]*(\")/\1$1\2/" "$CONFIG"
	rm -f "$CONFIG.bak"
}

# open_dir 在文件管理器里打开一个目录,开不了也不要紧:调用之前说了它在哪里。
open_dir() {
	local dir
	dir="$(cd "$1" && pwd)"
	case "$(uname -s)" in
	Darwin) open "$dir" || true ;;
	MINGW* | MSYS* | CYGWIN*) explorer.exe "$(cygpath -w "$dir" 2>/dev/null || echo "$dir")" || true ;;
	*) xdg-open "$dir" || true ;;
	esac
}

# platform_for 把目标写法换算成 mygo 的平台写法:简称 mac、windows、linux
# 各换成对应平台,mygo 原生写法(GOOS/GOARCH 等)原样保留,多个用逗号分开。
platform_for() {
	local target=$1 t
	case $target in
	all) echo "darwin/universal,windows/amd64,linux/amd64" && return ;;
	esac
	local IFS=, out=()
	for t in $target; do
		case $t in
		mac | darwin) out+=(darwin/universal) ;;
		windows) out+=(windows/amd64) ;;
		linux) out+=(linux/amd64) ;;
		*) out+=("$t") ;;
		esac
	done
	echo "${out[*]}"
}

cmd_build() {
	local target=${1:-all} platform p where=$OUT
	# 目标后面的参数原样交给 mygo build,如 -upload。
	local extra=()
	if [[ $# -gt 0 ]]; then
		shift
		extra=("$@")
	fi
	local dirs=() flags=()
	platform="$(platform_for "$target")"
	# 产物在 build/<系统>-<架构> 里。先清掉要打的那几个,免得旧版本的包混在里面。
	for p in ${platform//,/ }; do
		dirs+=("${p//\//-}")
		rm -rf "$OUT/${p//\//-}"
	done
	local no_installer=
	if [[ "$platform" == *windows* ]] && ! command -v makensis >/dev/null 2>&1; then
		no_installer=1
		flags+=(-skip-installer)
	fi
	if [[ ${#dirs[@]} -eq 1 ]]; then
		where=$OUT/${dirs[0]}
	fi

	echo "正在构建 GoBackup $(current_version):$platform"
	# flags、extra 为空时 bash 3.2 不能直接展开它们,所以这样写。
	go tool mygo build -platform "$platform" ${flags[@]+"${flags[@]}"} ${extra[@]+"${extra[@]}"}

	if [[ -n $no_installer ]]; then
		echo "没有安装 NSIS(makensis):Windows 只生成了 iBackup.exe,没有安装包。"
	fi
	echo
	echo "产物目录:$PWD/$where"
	open_dir "$where"
}

# bump 是版本 version 升过 part(patch、minor 或 major)之后的。
bump() {
	local part=$1 old=$2 major minor patch release
	# 预发布版(1.2.0-beta.1)的 patch 升级就是它自己的正式版。
	release=${old%%[-+]*}
	IFS=. read -r major minor patch <<<"$release"
	case $part in
	patch)
		if [[ $release != "$old" ]]; then echo "$release"
		else echo "$major.$minor.$((patch + 1))"; fi
		;;
	minor) echo "$major.$((minor + 1)).0" ;;
	major) echo "$((major + 1)).0.0" ;;
	esac
}

cmd_version() {
	local old new
	old="$(current_version)"
	if [[ ! $old =~ ^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$ ]]; then
		echo "$CONFIG 里的版本号 \"$old\" 不是 X.Y.Z,没法升。"
		return 1
	fi
	case ${1:-} in
	patch | minor | major) new="$(bump "$1" "$old")" ;;
	"")
		echo "用法:./build.sh version patch|minor|major|X.Y.Z"
		echo "现在的版本是 ${old}。"
		return 1
		;;
	*)
		if [[ ! $1 =~ ^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$ ]]; then
			echo "版本号应该是 X.Y.Z,如 1.2.0 或 1.2.0-beta.1,而不是 \"$1\"。"
			return 1
		fi
		new=$1
		;;
	esac
	set_version "$new"
	echo "版本 $old → $new(写在 $CONFIG 里)。接着运行 ./build.sh build 打包。"
}

if ! command -v go >/dev/null 2>&1; then
	echo "没有找到 go。请先安装 Go 1.27.3 或更新的版本:https://go.dev/dl/"
	exit 1
fi

case ${1:-help} in
build) shift; cmd_build "$@" ;;
version) shift; cmd_version "$@" ;;
dev) shift; go tool mygo dev "$@" ;;
test)
	CGO_ENABLED=0 go test ./...
	go vet ./...
	go tool mygo vet .
	;;
help | -h | --help | *)
	cat <<'EOF'
用法:./build.sh <命令>

  build [mac|windows|linux|all]    打包构建,完成后打开产物目录(默认三个平台都打)
  version patch|minor|major|X.Y.Z  升级版本号
  dev                              开发模式:改动后界面自动刷新
  test                             测试与静态检查
EOF
	;;
esac
