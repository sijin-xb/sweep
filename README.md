# sweep

`sweep` 是一个面向 Linux 的终端磁盘清理工具。它可以扫描常见缓存、开发目录中的可再生构建产物，以及内容重复的文件。

它的基本原则是：**先检查，再执行**。扫描和清理命令默认只显示计划；只有显式传入 `--apply` 才会执行修改。不同类型的文件采用不同处理方式：缓存默认移入回收站，构建产物直接删除，重复文件则在选择保留规则后移入回收站。

## 功能概览

- **缓存扫描**：检查包管理器、语言工具链、编辑器和浏览器缓存。
- **构建产物清理**：在开发目录中识别 `target`、`node_modules`、`dist` 等可再生成目录。
- **重复文件检测**：先按文件大小筛选，再使用 SHA-256 比较内容；硬链接不会被重复计数。
- **交互菜单**：不带参数并在交互式终端中运行时，可以通过菜单选择操作。
- **安全限制**：内置受保护路径；清理构建产物前会检查 Git 工作区状态。
- **回收站与恢复记录**：优先使用桌面回收站；无法使用时回退到 sweep 自己的本地回收目录，并记录可恢复的移动。

## 安装

从 Go 模块安装：

```sh
go install github.com/sijin-xb/sweep@latest
```

或从源码构建：

```sh
git clone https://github.com/sijin-xb/sweep.git
cd sweep
mkdir -p ~/.local/bin
go build -trimpath -ldflags="-s -w" -o ~/.local/bin/sweep .
```

确保 `$(go env GOPATH)/bin` 或 `~/.local/bin` 已加入 `PATH`。从源码构建需要 Go 1.24 或更新版本。

### 运行依赖

`sweep` 本身是单个可执行文件，不需要额外运行时。以下命令是可选依赖：

| 命令 | 用途 | 不可用时的行为 |
|---|---|---|
| `git` | 检查构建产物所属仓库的工作区和 upstream 状态 | 仓库内的构建产物无法通过安全检查时会被跳过 |
| `gio` | 将文件移入桌面环境的系统回收站 | 回退到 sweep 的本地回收目录 |
| `df` | 估算执行前后的文件系统已用空间变化 | 无法显示文件系统层面的实际空间变化 |

## 快速开始

```sh
sweep scan
sweep clean
sweep clean --category language-cache
sweep clean --category language-cache --apply
```

建议第一次使用时先运行 `sweep scan`，检查路径和体积，再按类别执行清理。

> **注意：** `sweep clean --apply` 会执行当前扫描结果中所有允许自动处理的项目，不会逐项再次询问。构建产物会被直接删除；默认配置下其他可清理缓存会移入回收站。标记为 `review` 的旧版本项目不会被自动删除。

## 使用方式

### 交互模式

在交互式终端中，不带参数运行 `sweep` 会打开主菜单。`sweep clean`、`sweep dev`、`sweep dupes` 和 `sweep undo` 在未指定相关选项时也可以进入对应菜单。

当标准输入不是终端时，程序不会尝试显示交互菜单，而是按命令参数直接执行：未传入 `--apply` 的清理操作仍只做预览；不带子命令运行 `sweep` 时输出帮助。这使命令可以用于脚本和管道。

### 命令一览

| 命令 | 用途 | 默认行为 |
|---|---|---|
| `sweep scan` | 扫描已配置的缓存和构建产物 | 只读 |
| `sweep clean` | 按类别清理扫描结果 | 预览；交互终端中进入菜单 |
| `sweep dev [ROOT]` | 扫描指定开发目录中的构建产物 | 预览 |
| `sweep dupes [ROOT]` | 查找重复文件 | 只生成报告 |
| `sweep undo` | 预览可恢复的本地回收站移动记录 | 只读 |

所有命令都支持 `--help`。全局选项 `--no-color` 可关闭彩色输出。

## 命令说明

### `sweep scan`

扫描配置中的缓存目录和开发目录构建产物，按文件大小降序输出类别、路径、估算体积、风险和处理方式。

```sh
sweep scan
sweep scan --max-depth 12
sweep scan --json
```

`--max-depth` 控制每个扫描根目录下的最大遍历深度，默认值为 `8`。超过深度限制的目录会单独列出；增大该值可以扩大扫描范围，但也会增加扫描时间。

JSON 模式输出扫描项目数组，字段包括 `category`、`path`、`bytes`、`risk`、`action` 和 `note`。如果扫描遇到深度截断，当前实现还会在数组后追加一个包含 `truncated` 字段的 JSON 值；此时输出是多个连续的 JSON 值，而不是单个 JSON 文档。

### `sweep clean`

按扫描类别清理缓存和构建产物。默认只预览，不修改文件。

```sh
sweep clean
sweep clean --category language-cache
sweep clean --category language-cache --apply
sweep clean --apply
```

`--category` 可使用以下类别名：

| 类别 | 内容 | 处理方式 |
|---|---|---|
| `package-cache` | 包管理器缓存 | 默认移入回收站 |
| `language-cache` | 语言和工具链缓存 | 默认移入回收站 |
| `editor-cache` | 编辑器、浏览器及桌面缓存 | 默认移入回收站 |
| `build-artifacts` | 项目构建产物 | 通过 Git 检查后直接删除 |
| `old-versions` | 旧版本下载或安装文件 | 仅提示，不自动删除 |
| `trash` | 已经位于回收站、尚未真正释放的文件 | 仅显示待清空状态 |

默认 `trash = true`。此时非构建产物会优先移入系统回收站；构建产物会直接删除。将配置中的 `trash` 设为 `false` 后，缓存也会直接删除。`old-versions` 始终是人工复核项，即使传入 `--apply` 也不会自动删除。

### `sweep dev [ROOT]`

在开发目录中查找配置所列的构建产物目录。指定 `ROOT` 时只扫描该目录；省略时，扫描配置中存在的 `dev_roots` 目录。

```sh
sweep dev
sweep dev ~/dev
sweep dev ~/dev --older-than 90d
sweep dev ~/dev --older-than 6m --max-depth 12
sweep dev ~/dev --older-than 90d --apply
```

可识别的时长单位：

| 单位 | 含义 |
|---|---|
| `d` | 天 |
| `w` | 周 |
| `m` | 30 天 |
| `y` | 365 天 |

`--older-than` 根据候选构建目录及其内容的最新修改时间进行筛选。只有整个目录树都超过指定时长未更新时，才会进入结果。`--max-depth` 默认是 `8`。

`dev --apply` 会直接删除通过检查的构建目录，不经过回收站。执行前会检查目录所属 Git 仓库：存在未提交改动、未推送提交，或无法确认 upstream 时，候选目录会被跳过。

### `sweep dupes [ROOT]`

按文件内容查找重复文件。默认扫描 `~/`，最小文件大小为 `10 MB`。工具先按大小分组，再计算 SHA-256；只有大小和哈希都相同的文件才会被归为一组。硬链接会被跳过。

```sh
sweep dupes
sweep dupes ~/dev --min-size 50
sweep dupes ~/ --min-size 100
sweep dupes ~/dev --min-size 10 --apply --keep newest
```

`--apply` 必须同时指定 `--keep`，否则只输出报告，不会移动文件。

| `--keep` | 保留规则 |
|---|---|
| `oldest` | 保留修改时间最早的文件 |
| `newest` | 保留修改时间最新的文件 |
| `shortest-path` | 优先保留目录层级较浅的文件；层级相同时保留路径较短的文件 |

其余重复文件会被移入系统回收站；未安装 `gio` 或当前挂载点不支持 `gio trash` 时，回退到 sweep 的本地回收目录。其他 `gio` 错误会作为操作失败报告。

**当前限制：** `dupes` 不读取 `config.toml` 中的 `whitelist` 和 `extra_protected`，也不执行 Git 工作区检查。它只应用程序内置的受保护路径规则。处理项目目录前，请仔细检查报告中的每个路径。

### `sweep undo`

预览或执行本地回收目录中的移动恢复。恢复时按记录倒序处理；如果原路径已经存在，会跳过该项，不会覆盖现有文件。

```sh
sweep undo
sweep undo --apply
```

`undo` **只恢复 sweep 本地回收目录中有 manifest 记录的移动**。如果文件成功进入了 `gio trash` 管理的系统回收站，应通过桌面环境或相应的回收站工具恢复；这类移动不会由 `sweep undo` 处理。

## 安全边界

`sweep` 的保护机制是多层的，但它不是备份工具。重要数据仍应保留独立备份。

### 默认预览

`clean`、`dev`、`dupes` 和 `undo` 默认只预览。实际修改需要显式传入 `--apply`。其中 `dupes --apply` 还必须提供 `--keep`。

### 内置受保护路径

程序硬编码保护以下类型的用户数据，配置无法取消这些保护：

- **凭据与密钥**：`.ssh`、`.gnupg`、`.aws`、`.kube`、`.password-store`、`.pki`、`.netrc`、`.pgpass`、`.docker/config.json`、`.config/gh`、`.config/git`
- **钱包**：`.wallet`、`.electrum`、`.bitcoin`、`.ethereum`
- **密码管理器和密钥环**：`.config/Bitwarden`、`.config/keepassxc`、`.config/1Password`、`.local/share/1Password`、`.local/share/keyrings`
- **邮件、浏览器和通信应用数据**：`.thunderbird`、`.mozilla`、`.config/mozilla`、`.config/google-chrome`、`.config/chromium`、`.config/zen`、`.config/BraveSoftware`、`.config/vivaldi`、`.config/opera`、`.config/Signal`、`.config/QQ`、`.config/Throne`
- **编辑器用户数据**：`.config/Code/User`、`.config/Code - OSS/User`、`.config/Cursor/User`

位于用户家目录之外的路径不会被清理。

### Git 仓库检查

对 `build-artifacts` 执行清理前，程序会检查所在仓库：

- 工作区存在未提交改动（包括未跟踪文件）时跳过；
- 存在尚未推送到 upstream 的提交时跳过；
- 没有 upstream、无法确认提交状态时跳过。

这项检查用于避免误删仍承载本地工作成果的构建目录。它只应用于缓存扫描中的构建产物和 `dev` 命令，不应用于 `dupes`。

### 回收站与恢复能力

默认配置下，`clean` 中的缓存和 `dupes` 找到的重复文件会优先交给 `gio trash`。如果系统没有 `gio`，或当前挂载点不支持该操作，则使用本地回收目录：

```text
${XDG_DATA_HOME:-~/.local/share}/sweep/trash
```

本地回收目录中的移动会写入 manifest：

```text
~/.local/share/sweep/manifest.tsv
```

`undo` 只处理 manifest 中的本地移动记录。直接删除的构建产物无法通过 `undo` 恢复；进入系统回收站的文件也不由 `sweep undo` 管理。

## 配置

配置文件路径为 `~/.config/sweep/config.toml`；如果设置了 `XDG_CONFIG_HOME`，则使用对应配置目录下的 `sweep/config.toml`。文件不存在时使用内置默认值。

下面是默认配置中的扫描路径。可以按需调整扫描根目录、保护目录和类别路径：

```toml
trash = true

dev_roots = ["~/dev", "~/code", "~/src", "~/projects", "~/workspace"]
whitelist = []
extra_protected = []

[categories]
package_cache = [
  "~/.cache/paru",
  "~/.cache/yay",
  "~/.cache/pikaur",
  "~/.cache/apt",
  "~/.cache/dnf",
  "~/.cache/zypper",
]
language_cache = [
  "~/.cache/go-build",
  "~/.npm/_npx",
  "~/.npm/_prebuilds",
  "~/.cache/uv",
  "~/.cache/pip",
  "~/.cache/pypoetry",
  "~/.cache/composer",
  "~/.cache/bundle",
  "~/.cache/deno",
]
editor_cache = [
  "~/.cache/google-chrome",
  "~/.cache/chromium",
  "~/.cache/mozilla",
  "~/.cache/tracker3",
  "~/.cache/thumbnails",
  "~/.cache/fontconfig",
  "~/.cache/JetBrains",
  "~/.config/Code/CachedData",
  "~/.config/Code/CachedExtensionVSIXs",
  "~/.config/Cursor/CachedData",
]
build_artifacts = [
  "target",
  "node_modules",
  "dist",
  "build",
  ".venv",
  "__pycache__",
  ".next",
  ".turbo",
  ".pytest_cache",
  ".mypy_cache",
  ".gradle",
]
old_versions = [
  "~/.gradle/wrapper/dists",
  "~/.sdkman/archives",
  "~/.nvm/.cache",
  "~/.rustup/downloads",
]
```

配置项说明：

| 配置项 | 作用 |
|---|---|
| `trash` | `clean` 清理非构建产物时是否使用回收站；默认 `true` |
| `dev_roots` | `scan` 和未指定根目录的 `dev` 命令使用的开发目录 |
| `whitelist` | 额外排除的路径及其子目录 |
| `extra_protected` | 额外保护的路径及其子目录 |
| `categories.*` | 各类别的扫描路径；`build_artifacts` 按目录名匹配 |

`whitelist` 和 `extra_protected` 都只能扩大保护范围，不能覆盖内置保护规则。它们会被 `scan`、`clean` 和 `dev` 使用；当前版本的 `dupes` 不读取这两个配置项。

只会扫描实际存在的目录。默认路径覆盖常见的 Arch、Debian、Fedora 和 openSUSE 包缓存，以及常见语言工具链、编辑器和构建目录；这不代表会自动发现系统中的所有缓存位置。

## 空间估算说明

目录体积按普通文件的逻辑大小累加，不等于文件系统一定能释放的物理空间：

- **btrfs 快照**可能继续引用已删除文件占用的 extent；
- **reflink 或共享 extent**可能导致同一份物理数据被重复计入；
- 移入回收站只改变文件位置，不会立即释放空间；
- `scan` 中的 `trash` 项表示待清空空间，不是本次操作可以直接释放的空间。

程序会在检测到 btrfs、Snapper 或 Timeshift 时给出提示。`clean` 和 `dupes` 在执行时会尝试通过 `df` 对比文件系统已用空间；这个数字仍可能受到快照、共享 extent 和其他并发文件操作影响。

## 测试

```sh
go test ./...
```

## 许可

[MIT License](LICENSE)
