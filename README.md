# sweep

Linux 终端磁盘清理工具：扫描缓存、开发目录中的可重建构建产物和重复文件，默认只预览，加 `--apply` 才执行。

## 安装

```sh
go install github.com/sijin-xb/sweep@latest
```

或从源码构建（Go 1.24+）：

```sh
git clone https://github.com/sijin-xb/sweep.git
cd sweep
go build -trimpath -ldflags="-s -w" -o ~/.local/bin/sweep .
```

可选依赖：`git`（清理构建产物前检查仓库状态）、`gio`（移入系统回收站，缺失时用本地回收目录）、`df`（统计实际释放空间）。

## 命令

| 命令 | 用途 | 默认 |
|---|---|---|
| `sweep scan` | 列出可清理的缓存和构建产物 | 只读 |
| `sweep clean` | 按类别清理 | 预览；交互终端中进菜单 |
| `sweep dev [ROOT]` | 扫描开发目录中的构建产物 | 预览 |
| `sweep dupes [ROOT]` | 按内容哈希查找重复文件 | 只出报告 |
| `sweep undo` | 回滚本地回收目录中的移动 | 只读 |

不带子命令运行 `sweep` 进入交互菜单。全局选项 `--no-color` 关闭彩色输出。

### `sweep scan`

```sh
sweep scan
sweep scan --max-depth 12
sweep scan --json
```

| 选项 | 说明 |
|---|---|
| `--max-depth N` | 每个根目录的最大遍历深度，默认 `8`；超出部分单独提示 |
| `--json` | 输出 JSON 数组，字段 `category`/`path`/`bytes`/`risk`/`action`/`note`；有截断时数组后再追加一个 `{"truncated":[...]}` |

### `sweep clean`

```sh
sweep clean
sweep clean --category language-cache
sweep clean --category language-cache --apply
```

| 选项 | 说明 |
|---|---|
| `--category NAME` | 只清理指定类别 |
| `--apply` | 实际执行；不加只预览 |
| `--all` | 清空全部 pacman 包缓存（等价 `pacman -Scc`，`paccache -rk0`）；默认只清旧包（`-Sc` 语义） |

系统项已并入默认 `clean`，无需额外开关：

```sh
sudo sweep clean --apply            # 家目录缓存 + 旧包缓存 + coredump + journal
sudo sweep clean --all --apply      # 再把包缓存清空（-Scc）
sweep clean --category system-package-cache   # 只清包缓存
```

| 类别 | 内容 | 处理 |
|---|---|---|
| `package-cache` | 包管理器缓存 | 移入回收站 |
| `language-cache` | 语言/工具链缓存 | 移入回收站 |
| `editor-cache` | 编辑器、浏览器缓存 | 移入回收站 |
| `build-artifacts` | 项目构建产物 | 通过 Git 检查后直接删除 |
| `old-versions` | 旧版本安装包 | 只提示，不删除 |
| `trash` | 回收站中未释放的文件 | 只显示 |
| `system-package-cache` | `/var/cache/pacman/pkg` | 经 `paccache` 清理，需要 root |
| `system-maintenance` | `/var/lib/systemd/coredump`、journal 超 100M | 需要 root |
| `aur-build-cache` | `~/.cache/paru/clone`、`~/.cache/yay` 中未安装的包 | 直接删除 |

配置 `trash = false` 时缓存也直接删除。`--apply` 会处理扫描结果中所有可自动处理项，不再逐项询问。

### `sweep dev [ROOT]`

```sh
sweep dev
sweep dev ~/dev --older-than 90d
sweep dev ~/dev --older-than 6m --max-depth 12
sweep dev ~/dev --older-than 90d --apply
```

| 选项 | 说明 |
|---|---|
| `ROOT` | 扫描根目录；省略时用配置中的 `dev_roots` |
| `--older-than` | 只处理超过该时长未改动的目录：`d` 天、`w` 周、`m` 30 天、`y` 365 天 |
| `--max-depth N` | 最大深度，默认 `8` |
| `--apply` | 直接删除，不进回收站 |

删除前检查所在 Git 仓库：有未提交改动、未推送提交，或无法确认 upstream 时跳过；但被 `.gitignore` 忽略的构建产物（`git check-ignore` 命中）不受工作区脏影响，直接放行。

### `sweep dupes [ROOT]`

```sh
sweep dupes ~/dev --min-size 50
sweep dupes ~/dev --min-size 10 --apply --keep newest
```

先按大小分组再算 SHA-256，硬链接跳过。默认根目录 `~/`，最小 `10 MB`。

| 选项 | 说明 |
|---|---|
| `--min-size N` | 最小文件大小（MB），默认 `10` |
| `--keep RULE` | `oldest` / `newest` / `shortest-path`，`--apply` 时必填 |
| `--apply` | 把未保留的副本移入回收站 |
| `--json` | 输出 JSON 数组，字段 `hash`/`size`/`files`/`keep`（只读） |

`dupes` 不读取 `whitelist` / `extra_protected`，也不做 Git 检查，只应用内置保护规则。

### `sweep undo`

```sh
sweep undo
sweep undo --apply
```

只恢复本地回收目录（`~/.local/share/sweep/trash`）中有 manifest 记录的移动，按倒序处理，原路径已存在则跳过。进入 `gio trash` 的文件需用桌面环境恢复。

### 系统维护（默认 `clean` / `scan` 一并处理）

- `/var/lib/systemd/coredump` 中的 `core.*` 文件（`find -delete`，需要 sudo）
- journal 超过 100M 时执行 `journalctl --vacuum-size=100M`
- `.pacnew` / `.pacsave` 只提示数量，不自动合并（用 `sudo pacdiff`）

## 配置

`~/.config/sweep/config.toml`（或 `$XDG_CONFIG_HOME/sweep/config.toml`），不存在时用内置默认值。

```toml
trash = true
dev_roots = ["~/dev", "~/code", "~/src", "~/projects", "~/workspace"]
whitelist = []
extra_protected = []

[categories]
package_cache = ["~/.cache/paru", "~/.cache/yay", "~/.cache/pikaur"]
language_cache = ["~/.cache/go-build", "~/.cache/uv", "~/.cache/pip", "~/.npm/_npx"]
editor_cache = ["~/.cache/google-chrome", "~/.cache/chromium", "~/.cache/JetBrains"]
build_artifacts = ["target", "node_modules", "dist", "build", ".venv", "__pycache__"]
old_versions = ["~/.gradle/wrapper/dists", "~/.rustup/downloads"]
```

| 配置项 | 作用 |
|---|---|
| `trash` | 非构建产物是否移入回收站 |
| `dev_roots` | `scan` 和 `dev` 的默认根目录 |
| `whitelist` | 排除的路径及子目录 |
| `extra_protected` | 额外保护的路径及子目录 |
| `categories.*` | 各类别的扫描路径；`build_artifacts` 按目录名匹配 |

内置保护路径（`.ssh`、`.gnupg`、`.aws`、钱包、浏览器用户数据等）无法通过配置取消；家目录外的路径不会被清理。目录体积按逻辑大小累加，btrfs 快照和 reflink 可能使实际释放低于显示值。

## 许可

[MIT License](LICENSE)
