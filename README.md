# GoBackup

把重要的文件原样备份到移动硬盘或 U 盘,需要的时候恢复到原来的位置。

用 Go 和 [mygo](https://github.com/egoist/mygo) 写的原生桌面应用,同一个程序跑在 Windows、macOS 和 Linux 上,界面不是网页。

| 浅色 | 深色 |
| --- | --- |
| ![内容列表,浅色](docs/sources-light.png) | ![内容列表,深色](docs/sources-dark.png) |

## 能做什么

- **多个备份任务。** 一个任务对应一组要备份的文件,各有各的备份位置。
- **一个任务一页,按步骤走。** 顶部一条时间轴:名称配置 → 内容列表 → 备份位置 → 备份记录,点节点或用方向键切换;走完的步是绿色,当前步是蓝色;「立即备份」固定在页面底部居中,内容再长也不随滚动跑。
- **一个任务里放文件或文件夹。** 点按钮选(隐藏文件也显示,`~/.zshrc` 这类直接勾),或者直接拖进来;一个文件夹里的东西跟着它走。
- **记住每个文件原来的位置。** 备份的时候记下它从哪里来。
- **恢复到原来的位置。** 原来的磁盘不在了(比如换过电脑),可以另选一个文件夹;目标处已经有同名文件时,会列出来让你决定保留现有的,还是用备份覆盖。
- **备份位置可以选磁盘。** 内置硬盘、移动硬盘、U 盘、网络磁盘都会列出来,也可以选任意文件夹;可以勾选「压缩备份」,备份在盘上省空间。
- **备份位置不会和备份内容打架。** 位置选在了要备份的文件夹里(或反过来)时,选位置、加内容、点备份三处都会拦下,不让备份把自己越备越大。
- **家里(`~`)的文件带着走。** 用户目录下的来源和备份位置记成 `~/…`,换电脑、换用户名,恢复还是回到新家对应的地方。
- **浅色、深色,或跟随系统。**
- **备份列表能带走。** 导出成一个文件,在另一台电脑上导入;插上备份盘也能直接把任务找回来。

每次备份留下一个可以单独恢复的版本;内容相同的文件在备份盘上只存一份,所以反复备份不会重复占用空间。

## 恢复

左边是选版本后逐个来源确认恢复到哪里,右边是目标处已有同名文件时的选择:

| 恢复,浅色 | 恢复,深色 |
| --- | --- |
| ![](docs/restore-light.png) | ![](docs/restore-dark.png) |

备份位置和备份内容冲突时(比如导入了别处配好的任务),页面会标出冲突,按钮也不可用;「清理空间」可以勾选要删除的版本,或一次清空全部(会先确认):

| 冲突提示,浅色 | 清理空间,浅色 |
| --- | --- |
| ![](docs/conflict-light.png) | ![](docs/clean-light.png) |

新建任务直接进入改名;每个版本旁边可以打开它在备份盘上的文件夹:

| 新建任务,浅色 | 备份记录,深色 |
| --- | --- |
| ![](docs/naming-light.png) | ![](docs/history-dark.png) |

选磁盘做备份位置、设置页,以及关于页:

| 选择备份位置 | 设置 | 关于 |
| --- | --- | --- |
| ![](docs/dest-picker-light.png) | ![](docs/settings-dark.png) | ![](docs/about-light.png) |

## 运行与打包

需要 Go 1.27.3 或更新的版本。

```sh
./build.sh dev      # 开发模式:改动后界面自动刷新
./build.sh build    # 打包,完成后打开产物目录
```

`build.sh` 支持的命令:

| 命令 | 做什么 |
| --- | --- |
| `./build.sh build [目标]` | 打包构建,完成后打开产物目录。目标可以是 `mac`、`windows`、`linux`、`all`(默认,三个都打),或 mygo 的写法如 `windows/arm64`,多个用逗号分开 |
| `./build.sh version patch\|minor\|major` | 升级 `mygo.json` 里的版本号,如 `0.1.0` → `0.1.1` |
| `./build.sh version X.Y.Z` | 把版本号设成指定的,如 `1.2.0`、`1.2.0-beta.1` |
| `./build.sh dev` | 开发模式 |
| `./build.sh test` | 测试与静态检查 |

产物在 `build/<系统>-<架构>/` 里:

| 平台 | 产物 |
| --- | --- |
| macOS | `GoBackup.app` 和 `gobackup-<版本>.dmg` |
| Windows | `GoBackup.exe`;装了 NSIS 时还有 `gobackup-setup-<版本>.exe` |
| Linux | `gobackup`,以及 `.deb`、`.rpm`、`.tar.gz`(带 `install.sh`)和 `PKGBUILD` |

在任何系统上都能打出全部平台的包,不需要 cgo。签名和 dmg 需要 macOS;Windows 的安装包需要 [NSIS](https://nsis.sourceforge.io/),没装就只生成 `GoBackup.exe`,不影响使用。

## 用 GitHub Actions 打包发布

仓库里有两条工作流:

- **CI**(`.github/workflows/ci.yml`):push 到 main 和每个 PR,在 macOS、Ubuntu、Windows 三个平台跑 `./build.sh test`。
- **发布**(`.github/workflows/release.yml`):推一个 `v` 开头的 tag,自动把版本号对齐 tag,在 macOS 上打 `GoBackup.app` 和 dmg,在 Ubuntu 上打 Windows 的 exe 和安装包(装 NSIS)、Linux 的 deb/rpm/tar.gz,最后发成一个 GitHub Release,附上各产物和 `checksums.txt`:

  ```sh
  git tag v0.2.0
  git push origin v0.2.0
  ```

  也可以在 Actions 页面手动触发(Run workflow),那样只打包、不发 Release。发布前记得把 `mygo.json` 里的 `identifier` 从 `com.example.ibackup` 改成自己的。

### 关于首次打开的提示

打包时 `mygo` 已经给 app 做了 **ad-hoc 本地签名**(不需要付费的 Apple 开发者账号):Apple Silicon 的 Mac 可以直接运行。发给别人的 app,**首次打开**会有一次「无法验证开发者」的提示——在 app 图标上**右键 → 打开**,或在「系统设置 → 隐私与安全性」里点「仍要打开」,之后就正常了。想让提示彻底消失(签名 + 公证)需要付费开发者账号,那是以后的事。

## 备份是怎么存的

备份位置下会有一个 `iBackup` 文件夹,每个任务一个子文件夹:

```
iBackup/<任务 ID>/
├── job.json          这个任务备份什么、备份到哪里
├── snapshots/        每次备份一个清单,记录每个文件当时的位置
└── objects/          文件内容,按 SHA-256 存放,相同的内容只有一份
```

- 文件先写到暂存目录,落盘之后才放进 `objects/`,最后才写版本清单。中途中断不会留下半截的版本。
- 下一次备份只处理大小或修改时间变了的文件。
- 勾了「压缩备份」的任务,新写入的文件以 zstd 压缩存放(对象名以 `.zst` 结尾);之前写入的原样保留,一个仓库里两种都有,恢复时自动识别。哈希仍按原始内容计算,去重不受影响。
- 「清理空间」勾选要删除的版本(或一次清空全部,会先确认),只被它们用到的文件会一并从备份盘清掉;今天刚写入的文件会保留。
- 把备份盘插到另一台电脑,用「从备份盘导入」可以把任务找回来。
- 「移除任务」时会问你要不要连备份盘上的文件一起删。

## 备份列表放在哪,怎么带走

任务列表(和应用的外观设置)保存在一个 SQLite 数据库里:`jobs.db`,放在系统给应用分配的用户数据目录下。完整路径显示在「设置」页的「备份列表」里。设置环境变量 `IBACKUP_DATA` 可以把它放到别处,比如和应用一起放在 U 盘上。

- **导出。** 菜单「任务 → 导出备份列表…」,或设置页的「导出…」,写出一个 `*.ibackup` 文件(它就是一个 SQLite 数据库,可以用任何 SQLite 工具打开)。里面是全部任务、各自的备份内容和位置,不含这台电脑的外观设置。
- **导入。** 菜单「任务 → 导入备份列表…」,或设置页的「导入…」。编号相同的任务不会覆盖本机的,只补上缺的。
- **从备份盘导入。** 每个任务在自己的备份目录里留了一份说明,所以只带着备份盘换电脑也能把任务找回来。
- **旧版本的数据。** 以前存在 `jobs.json` 里的任务,第一次启动时自动迁进数据库,旧文件改名为 `jobs.json.migrated` 留在旁边。

## 目录

```
main.go             窗口、菜单,把系统服务接进应用
app.go              应用状态:任务、进度、磁盘、后台工作
lists.go            备份列表的导出、导入
view.go             侧边栏、页面框架和共用的部件
job.go              任务页:时间轴、名称、内容、位置、记录,底部的备份按钮
dialogs.go          选择备份位置、恢复
settings.go         欢迎页和设置页
internal/store/     任务列表:SQLite 数据库、导出与导入
internal/volumes/   列出磁盘(三个平台各一个文件)
internal/backup/    备份引擎做的事:Backup、Restore、Prune,以及在磁盘上找任务
├── overlap.go      备份位置和备份内容的冲突检查
├── model/          引擎的词汇:任务、来源、版本、条目
├── disk/           各系统不同的地方:剩余空间、把写入落到磁盘
├── repo/           备份盘上的目录:对象、版本清单、任务说明
└── scan/           遍历要备份的文件
```

引擎按“谁知道什么”分包:`model` 只有数据类型,不依赖别的;`disk`、`repo`、`scan` 各管一件事;`internal/backup` 自己只剩把它们串起来的几个动作,应用只用得着它和 `model`、`repo`、`scan`、`disk` 的几个函数。

## 开发

```sh
./build.sh test                                  # 测试、go vet、mygo vet
IBACKUP_RENDER=/tmp/shots go test -run TestRender # 把各个页面画成 PNG
go build -tags capture -o /tmp/ibackup-capture .  # 真实窗口的截图版本
IBACKUP_CAPTURE=/tmp/shots /tmp/ibackup-capture
```

`capture` 是一个构建标签:带上它,程序启动后会自己备份两次、截几张图,然后退出,用来在没有屏幕录制权限的机器上看真实窗口的样子。

发布之前把 `mygo.json` 里的 `identifier` 从 `com.example.ibackup` 改成自己的。

## 还没做的

- 没有加密,备份盘上的文件内容(压缩与否之外)是原样保存的。
- 没有定时或自动备份,每次都要点「立即备份」。
- 只备份到本地磁盘,不支持网络存储服务。

## 数据与免责声明

- **数据都在本地。** GoBackup 是本地应用:任务列表存在你自己的电脑上,备份内容写进你自己选择的磁盘,不经手任何服务器,也没有账号。
- **没有万无一失的备份。** 磁盘会坏,文件会被误删,备份也不例外。请养成验证的习惯:在「备份记录」里挑一个版本点「恢复…」,确认拿得回来;重要的东西建议保留多份、放在不同的磁盘上。
- **免责。** 本软件按「现状」提供,不附带任何明示或默示的担保。对于使用本软件导致的任何数据丢失、损坏或其他损失,作者不承担任何责任;下载和使用本软件,即表示你理解并接受这一点。

## 致谢

- [mygo](https://github.com/egoist/mygo) — 用 Go 写跨平台原生界面的框架。GoBackup 的窗口、控件、三平台打包全是它撑起来的,界面不是网页。
- [klauspost/compress](https://github.com/klauspost/compress) — 压缩备份用的 zstd。
- [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) — 纯 Go 的 SQLite,任务列表存在它上面。

## 许可证

[MIT](LICENSE)。可以自由使用、修改和分发,不提供担保;全文见 [LICENSE](LICENSE)。
