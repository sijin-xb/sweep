# sweep

磁盘清理 CLI。默认只读预览，删除类操作要显式 `--apply`。在终端里不带参数运行会进交互菜单。

## 安装

```sh
go install github.com/sijin-xb/sweep@latest
```

或从源码构建：

```sh
git clone https://github.com/sijin-xb/sweep
cd sweep
go build -trimpath -ldflags="-s -w" -o ~/.local/bin/sweep .
```

单二进制。`git` 用于检查仓库状态，`gio` 用于系统回收站；没有 `gio` 时退回到 `~/.local/share/sweep/trash`，`undo` 一样能恢复。

## 用法

```sh
sweep              # 交互菜单
sweep clean        # 交互选择清理策略
sweep scan         # 只读扫描
```

菜单之外的显式参数适合写脚本。stdin 不是终端时自动走非交互模式。

### `sweep scan [--json] [--max-depth N]`

按类别输出体积表。默认扫描深度 8 层，超过的部分在末尾提示。

```sh
sweep scan
sweep scan --json | jq '.[] | select(.risk=="high")'
sweep scan --max-depth 12
```

### `sweep clean [--apply] [--category C]`

按类别清理，默认 dry-run。`--apply` 后用 `df` 前后差报告实际释放量。

```sh
sweep clean
sweep clean --category language-cache --apply
```

类别：`package-cache`、`language-cache`、`editor-cache`、`build-artifacts`、`old-versions`。`old-versions` 只提示不删除。

### `sweep dev [root] [--older-than AGE] [--max-depth N] [--apply]`

扫描开发目录下的可再生构建产物。不给 root 时依次尝试 `dev_roots` 配置里存在的目录（默认 `~/dev`、`~/code`、`~/src`、`~/projects`、`~/workspace`）。

```sh
sweep dev --older-than 90d
sweep dev ~/work --max-depth 12
sweep dev --older-than 90d --apply
```

AGE 格式：`90d`、`2w`、`6m`、`1y`。

### `sweep dupes [root] [--min-size MB] [--apply --keep RULE]`

按 SHA-256 找重复文件，跳过硬链接（nlink > 1）。

`--apply` 必须同时给 `--keep`，否则只出报告、零改动：

```sh
sweep dupes ~/dev --min-size 10
sweep dupes ~/dev --min-size 10 --apply --keep newest
sweep dupes ~/ --min-size 100 --apply --keep shortest-path
```

| `--keep` | 保留规则 |
|---|---|
| `oldest` | 修改时间最早的一份 |
| `newest` | 修改时间最新的一份 |
| `shortest-path` | 路径层级最浅的一份（同层取路径最短） |

### `sweep undo [--apply]`

按 `~/.local/share/sweep/manifest.tsv` 倒序回滚记录的移动。目标已存在时跳过，不覆盖。

## 安全模型

1. **默认 dry-run**：`clean`、`dev`、`dupes`、`undo` 不加 `--apply` 不改动任何文件。
2. **保护名单硬编码**，参数和配置都无法绕过：
   - 凭据与密钥：`.ssh`、`.gnupg`、`.aws`、`.kube`、`.password-store`、`.pki`、`.netrc`、`.pgpass`、`.local/share/keyrings`、`.docker/config.json`
   - 钱包：`.wallet`、`.electrum`、`.bitcoin`、`.ethereum`
   - 密码与消息：`.config/Bitwarden`、`.config/keepassxc`、`.config/1Password`、`.config/Signal`、`.local/share/1Password`
   - 邮件与浏览器：`.thunderbird`、`.mozilla`、`.config/mozilla`、`.config/google-chrome`、`.config/chromium`、`.config/zen`、`.config/BraveSoftware`、`.config/vivaldi`、`.config/opera`
   - 编辑器用户数据：`.config/Code/User`、`.config/Code - OSS/User`、`.config/Cursor/User`
   - 其他：`.config/gh`、`.config/git`、`.config/QQ`、`.config/Throne`
   - 家目录以外的路径一律拒绝
3. **git 仓库保护**：清理构建产物前检查所在仓库。有未提交改动、未推送提交、或无 upstream（无法确认已推送）时跳过并提示原因。
4. **回收站优先**：非构建产物走 `gio trash`；`gio` 不可用或目标在 tmpfs 上时，移动到 `~/.local/share/sweep/trash` 并记入 manifest。构建产物直接删除（可重建）。回收站体积在 `scan` 里单列为 `pending`，不计入已释放。
5. **中风险不自动执行**：`old-versions` 标记为 `review`，`clean --apply` 也不删。
6. **配置只能收紧**：`whitelist` 和 `extra_protected` 只增加保护范围，缩小不了硬编码名单。

## 文件系统说明

`scan` 的体积是逻辑大小求和，在 btrfs 上是上界：

- 快照（snapper / timeshift）可能持有已删除文件的 extents，实际释放低于预估；
- reflink / 共享 extent 会让多个路径的体积重复计算。

检测到 btrfs 会打印提示，检测到 snapper/timeshift 会额外告警。`clean --apply` 和 `dupes --apply` 用 `df` 前后差报告实际释放，和预估差距较大属正常。

查快照占用（需 root）：

```sh
sudo snapper -c root list
sudo btrfs filesystem du -s --human-readable /.snapshots/*
sudo btrfs qgroup show /
```

## 配置

`~/.config/sweep/config.toml`，不存在时用内置默认值：

```toml
trash = true
min_file_size_mb = 10
older_than_days = 90

dev_roots = ["~/dev", "~/code", "~/src"]
whitelist = ["~/dev/keepme"]
extra_protected = ["~/work/client"]

[categories]
package_cache = ["~/.cache/paru", "~/.cache/yay"]
language_cache = ["~/.cache/go-build", "~/.npm/_npx"]
editor_cache = ["~/.cache/thumbnails"]
build_artifacts = ["target", "node_modules", "dist", "build"]
old_versions = ["~/.gradle/wrapper/dists"]
```

默认值覆盖 Arch（paru/yay/pikaur）、Debian（apt）、Fedora（dnf）、openSUSE（zypper）的包缓存，以及常见语言和编辑器缓存。不存在的路径会被跳过。

## 测试

```sh
go test ./...
```

覆盖 dry-run 零改动、apply 执行、保护路径、git 脏仓库跳过、硬链接不误报、
嵌套构建目录只计一次、`--max-depth` 截断、`dupes --apply` 缺 `--keep` 时零改动、
三种 keep 规则、回收站与本地回收站回退、manifest 回滚与冲突、菜单输入解析。
