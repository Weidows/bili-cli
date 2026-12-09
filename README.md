# bili-cli

[![CI](https://github.com/weidows/bili-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/weidows/bili-cli/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/weidows/bili-cli)](https://github.com/weidows/bili-cli/releases/latest)

![bili-cli banner](assets/banner.png)

Bilibili 的 Go 命令行客户端：在终端浏览视频、UP 主、收藏、历史与动态，支持字幕、AI 总结、评论、音频提取，以及 AI Agent 友好的结构化输出。

> 本项目是 [jackwener/bilibili-cli](https://github.com/jackwener/bilibili-cli) 的 Go 重写版，直接调用 B 站 Web API，不再依赖 `bilibili-api-python`。命令与输出 schema 保持兼容，旧版凭证文件会在首次运行时自动迁移。

## 特性

- 单二进制，无 Python / SDK 运行时
- 直接对接最新 Web 接口，内置 WBI 签名、`buvid3/buvid4/b_nut` 指纹预热与 `dm_img_*` 风控参数
- 原生读取本地浏览器 Cookie：Chrome / Edge / Brave / Chromium / Firefox（Windows DPAPI + AES-GCM，macOS Keychain + AES-CBC，Linux Secret Service / peanuts）
- 扫码登录（终端二维码）
- `--json` / `--yaml` 统一信封，非 TTY 默认 YAML
- 视频字幕（纯文本 / 时间轴 / SRT）、AI 总结、热门评论、相关推荐、标签与分区
- 收藏/取消收藏、收藏夹新建/编辑/删除、简介/封面、内容搜索排序、批量增删、移动/复制、清理失效、收藏的收藏夹
- 评论点赞/回复、动态点赞/详情
- 粉丝列表、关注/取关
- 弹幕拉取
- 消息中心：未读数、回复/@/点赞通知、系统通知会话、私信会话/记录/发送
- 创作中心：数据概览、稿件列表、编辑、删除、本地视频投稿
- 视频下载：单个视频/收藏夹/合集/UP 全部投稿，DASH 音视频 ffmpeg 合并、限速、筛选、封面、间隔、增量备份
- 音频下载，切分为 16kHz 单声道 PCM WAV（ASR 就绪）
- 支持 BV 号、`av` 号、完整视频链接与 `b23.tv` 短链
- Windows / macOS / Linux 交叉编译

## 安装

需要 Go 1.26+。

```bash
go install github.com/weidows/bili-cli@latest
```

或从 [Releases](https://github.com/weidows/bili-cli/releases/latest) 下载 Windows / Linux / macOS 预编译二进制。

或从源码构建：

```bash
git clone https://github.com/weidows/bili-cli.git
cd bili-cli
go build -o bin/bili .        # Linux/macOS
go build -o bin/bili.exe .    # Windows
```

音频切分需要系统安装 `ffmpeg` 并位于 `PATH`；`--no-split` 不需要 ffmpeg。

## 快速开始

```bash
bili login                          # 扫码登录
bili status                         # 检查登录状态
bili video BV1GJ411x7h7             # 视频详情
bili video BV1GJ411x7h7 --subtitle  # 字幕
bili video BV1GJ411x7h7 -st         # 带时间轴字幕（兼容原版 -st）
bili video BV1GJ411x7h7 --ai -c -r  # AI 总结 + 评论 + 相关推荐
```

## 认证

按以下顺序解析：

1. `--cookie "SESSDATA=...; ..."`（或 `BILI_COOKIE` 环境变量）
2. `~/.config/bili-cli/credential.json`（默认位置；可用 `--config-dir` 或 `BILI_CONFIG_DIR` 覆盖）
3. 本地浏览器 Cookie（首次执行需要登录的命令时导入，并校验后保存）
4. `bili login` 扫码登录

说明：

- 公开命令（`video` / `user` / `hot` / `rank` / `search`）不需要登录。
- 字幕、AI 总结、收藏、关注、历史、稍后再看、动态与写操作需要登录。
- 点赞 / 投币 / 三连 / 取关 / 发动态 / 删动态需要凭证包含 CSRF 字段（`bili_jct`）。
- `--no-browser` 可禁用浏览器 Cookie 导入。
- 默认配置目录为 `~/.config/bili-cli`（若设置 `XDG_CONFIG_HOME` 则为 `$XDG_CONFIG_HOME/bili-cli`）。
- `--config-dir DIR` 或 `BILI_CONFIG_DIR` 可覆盖配置目录。
- 旧版 `~/.bilibili-cli` 中的凭证与指纹会在首次运行时自动迁移。

## 命令

### 账号

```bash
bili login
bili logout
bili status [--json|--yaml]
bili whoami [--json|--yaml]
bili unread                              # 未读消息数
bili messages [--type reply|at|like] [--max 20]
bili system                              # 系统通知会话
bili pm [--type all|users|system|unfollowed|fans|blocked]
bili pm <UID>                            # 私信聊天记录
bili pm send <UID> <内容>                 # 发送文本私信
```

### 视频与用户

```bash
bili video <BV号|av号|URL> [--subtitle] [--subtitle-timeline] [--subtitle-format timeline|srt]
                            [--comments] [--comments-count 20] [--ai] [--related] [--tags]
bili user <UID|用户名>
bili user-videos <UID|用户名> --max 20
```

### 弹幕与动态

```bash
bili danmaku <BV号|URL> [--part 1] [--max 200]
bili dynamic-show <动态ID>
```

### 发现

```bash
bili hot [--page 1] [--max 20]
bili zones                                  # 列出视频分区
bili region <分区ID或名称> [--page 1] [--max 20]
bili rank [--zone 0|动画|1] [--day 3|7] [--max 20]
bili search <关键词> [--type user|video] [--page 1] [--max 20]
```

### 收藏与时间线

```bash
bili favorites                    # 收藏夹列表
bili favorites <收藏夹ID> [--page 1] [--keyword 关键词] [--order mtime|view|pubtime]
                            [--tid 分区]
bili favorites info <收藏夹ID>
bili favorites create <名称> [--private] [--intro 简介] [--cover 封面URL]
bili favorites edit <收藏夹ID> [--title 新名] [--intro 简介] [--cover URL] [--private|--public]
bili favorites delete <收藏夹ID...> [--yes]
bili favorites add <收藏夹ID> <BV号或URL...>
bili favorites remove <收藏夹ID> <BV号或URL...> [--yes]
bili favorites clean <收藏夹ID> [--yes]
bili favorites move <源收藏夹ID> <目标收藏夹ID> <BV号或URL...>
bili favorites copy <源收藏夹ID> <目标收藏夹ID> <BV号或URL...>
bili favorites ids <收藏夹ID>
bili favorites collected [--page 1] [--max 20]
bili following [--page 1]
bili fans [UID|用户名] [--page 1]
bili history [--page 1] [--max 30]
bili history delete <BV号|URL> [--yes]
bili history clear --yes
bili watch-later
bili watch-later add <BV号|URL>
bili watch-later remove <BV号|URL>
bili watch-later clear --yes
bili feed [--offset <cursor>]
bili my-dynamics [--offset <cursor>] [--max 20]
```

### 互动

```bash
bili like <BV号|URL> [--undo]
bili coin <BV号|URL> --num 1|2
bili triple <BV号|URL>
bili favorite <BV号|URL> --folder <收藏夹ID> [--undo]
bili comment-like <BV号|URL> <评论ID> [--undo]
bili comment-reply <BV号|URL> <评论ID> "内容" [--root <根评论ID>]
bili dynamic-like <动态ID> [--undo]
bili follow <UID>
bili unfollow <UID> [--yes]
bili dynamic-post "文本" [--from-file FILE]
bili dynamic-delete <动态ID> [--yes]
```

### 创作中心

```bash
bili creator                 # 播放/粉丝/点赞/投币/收藏等总览
bili creator-videos [--page 1] [--max 20]
bili creator-edit <BV号|URL> [--title 标题] [--desc 简介] [--tag 标签] [--tid 分区]
                              [--filename 存储文件名] [--from-json FILE] [--dry-run]
bili creator-delete <BV号|URL> [--yes]
bili creator-upload <文件路径> --title 标题 --tag 标签 [--tid 21] [--desc 简介]
                              [--copyright 1|2] [--private] [--no-reprint] [--push-dynamic] [--yes]
```

### 下载

```bash
# 单个视频（自动下载全部分P）
bili download video <BV号|URL> -o ./downloads --limit-rate 2M

# 下载该视频所属的整个合集
bili download video <BV号|URL> --collection

# 增量备份收藏夹
bili download favorites <收藏夹ID> -o ./backup

# 下载 UP 主全部投稿
bili download up <UID|用户名> -o ./downloads

# 下载合集（支持合集 URL 或 ID + --up）
bili download season <合集ID|合集URL> [--up <UID>]

# 只下载 5 分钟以内的视频
bili download up <UID|用户名> --max-duration 5m

# 跳过 10 分钟以上的长视频
bili download favorites <收藏夹ID> --max-duration 10m
```

通用选项：

- `-o, --output`：输出根目录，默认 `./downloads`
- `--limit-rate 500K|2M|3MB/s|0`：单流下载限速，降低触发风控概率
- `--since YYYY-MM-DD` / `--until YYYY-MM-DD`：按投稿日期筛选
- `--include 正则` / `--exclude 正则`：按标题筛选
- `--min-duration 5m` / `--max-duration 10m`：按视频总时长筛选，支持 `90s`、`10m`、`1h30m`、`10min`
- `--max N`：最多下载 N 个；0 为全部
- `--cover`：同时下载封面；单P保存为 `<标题> [BV号].cover.jpg/webp`，多P保存为视频子目录内的 `cover.jpg/webp`
- `--interval 60s`：每个视频之间等待指定时间，降低风控概率
- `--force`：忽略增量状态强制重下
- `--dry-run`：只列出将下载的内容

输出结构：

```text
downloads/
├── .bili-cli-download.json
├── up/<UP名> (<UID>)/
│   ├── 单P视频 [BV号].mp4
│   ├── 单P视频 [BV号].cover.jpg
│   └── 多P视频 [BV号]/
│       ├── P1 分P标题 [BV号].mp4
│       ├── P2 分P标题 [BV号].mp4
│       └── cover.jpg
├── favorites/<收藏夹名> (<ID>)/
└── season/<合集名> (<ID>)/
```

单P视频直接放在来源目录；多P视频会自动建立 `<视频标题> [BV号]/` 子目录，把所有分P和封面收进去。增量状态统一保存在输出根目录的 `.bili-cli-download.json`，按来源目录分组；再次执行会跳过已完成的视频/分P。旧版本放在各来源目录下的状态文件会在下次实际运行时自动合并并删除。即使状态文件丢失，也会根据文件名中的 `[BV号]` 识别已下载文件。

下载说明：

- DASH 音视频流会用 `ffmpeg -c copy` 合并为 MP4，需要系统安装 `ffmpeg` 并加入 `PATH`
- 优先选择 AVC（通常 1080p）以获得较好兼容性；没有 AVC 时选择最高码率流
- 多P视频会下载全部分P，并统一放进 `<视频标题> [BV号]/` 子目录
- 无音轨视频（DASH 只有视频流）会直接封装为无声 MP4，不再报“缺少音频流”
- 付费/充电/大会员视频若只返回预览片段或无法获取视频流，会标记为“不可用”并跳过，不影响其它视频
- 收藏夹备份需要登录；登录后能获取更高清晰度，未登录可能只能拿到较低画质
- 批量下载时每行都会带批次进度，如 `[3/120] ▶ BV1xx…`、`[3/120] ⏳ 等待 20s…`、`[3/120] 视频 45.2% (12.0 MB / 26.5 MB)`；多P视频再叠加 `P2/5`。单个视频下载不显示批次号

### 音频

```bash
bili audio <BV号|URL>                 # 下载并切分为 25 秒 WAV
bili audio <BV号|URL> --segment 60    # 每段 60 秒
bili audio <BV号|URL> --no-split      # 保存完整 m4a
bili audio <BV号|URL> -o ~/data/      # 自定义输出目录
```

默认输出到系统临时目录 `bili-cli/<标题>/`。

## 结构化输出

`--json` 与 `--yaml` 输出统一信封（`schema_version: "1"`）：

```json
{
  "ok": true,
  "schema_version": "1",
  "data": {}
}
```

出错时：

```json
{
  "ok": false,
  "schema_version": "1",
  "error": {
    "code": "not_authenticated",
    "message": "未登录，请运行 bili login"
  }
}
```

输出策略：

- 显式 `--json` / `--yaml` 优先，二者不能同时使用
- 环境变量 `OUTPUT=yaml|json|rich|auto` 可覆盖默认
- stdout 不是 TTY 时自动使用 YAML（适合 Agent 与管道）
- `OUTPUT=rich` 强制人类可读表格

主要 payload：

| 命令 | data |
| --- | --- |
| `status` | `{authenticated, user}` |
| `whoami` / `user` | `{user, relation}` |
| `video` | `{video, tags, subtitle, ai_summary, comments, related, warnings}` |
| `hot` | `{items, page, count}` |
| `rank` | `{items, day, count, zone, zone_name}` |
| `zones` | 数组 |
| `region` | `{zone, zone_name, page, count, items}` |
| `danmaku` | `{bvid, cid, part, total, count, items}` |
| `dynamic-show` | `{item}` |
| `search` / `user-videos` | 数组 |
| `favorites` | 数组；带 ID 时为 `{folder_id, page, page_size, keyword, order, tid, has_more, items}` |
| `favorites info` | 收藏夹元数据 |
| `favorites ids` | 收藏内容 ID 数组 |
| `favorites collected` | `{page, total, items}` |
| `following` / `fans` | `{page, total, items}` |
| `history` | `{page, count, items}` |
| `watch-later` | `{count, items}` |
| `feed` / `my-dynamics` | `{items, next_offset, ...}` |
| `messages` | `{type, items, next}` |
| `unread` | 未读计数对象 |
| `pm` | `{type, sessions, has_more}` |
| `pm <UID>` | `{talker_id, name, session_type, has_more, messages}` |
| `system` | `{type, sessions, has_more}` |
| `creator` | `{stats}` |
| `creator-videos` | `{page, count, total, items}` |
| `creator-edit --dry-run` | `{dry_run, payload}` |
| `download` | `{source, output_dir, selected, downloaded, covers, skipped, unavailable, failed}` |
| `download --dry-run` | `{dry_run, source, output_dir, selected, skipped, items}` |
| 写操作 | `{success, action, ...}` |

错误码：`invalid_input`、`not_authenticated`、`permission_denied`、`not_found`、`rate_limited`、`network_error`、`upstream_error`、`internal_error`。

## 与 Python 版的差异

保留全部命令与结构化输出 schema，主要内部改进：

- **不再依赖 `bilibili-api-python`**：直接请求 Web 接口，错误码、重试、超时与风控提示可控。
- **最新接口**：WBI 搜索、`space/wbi/acc/info`、`player/wbi/v2` 字幕、`reply/wbi/main` 游标评论、`polymer` 动态、`v3/fav` 收藏、`history/cursor` 历史。
- **主动维护匿名指纹**：首次请求访问主页获取 `buvid3` + `b_nut`，补充 `buvid4`，持久化到 `buvid.json`，显著降低 `-352/412`。
- **减少重复请求**：复用 `DedeUserID`，评论复用视频 `aid`，不再为同一页面重复拉取视频信息。
- **原生 Cookie 导入**：复制浏览器 SQLite 到临时目录避免锁库；Windows 支持 DPAPI + AES-GCM，macOS 支持 Keychain + AES-CBC，Linux 支持 Secret Service / peanuts，Firefox 直接读取。
- **写操作不重试**：避免重复投币/发动态。
- **音频切分改用 ffmpeg**：不再依赖 PyAV，输出仍为 16kHz 单声道 PCM WAV。
- **新增**：`av` 号与 `b23.tv` 短链、`--comments-count`、`--tags`、`--cookie`、`--no-browser`、`--config-dir`、`--timeout`。
- **新增功能**：收藏/取消收藏、收藏夹 CRUD、稍后再看增删清空、历史删除清空、粉丝列表、关注、评论点赞/回复、动态点赞/详情、分区浏览与分区排行、弹幕拉取、通知/私信、创作中心统计/编辑/删除/投稿。
- **移除**：`my-dynamics --top/--no-top`（新版空间动态接口不提供该开关）。

兼容性说明：

- 原版 `-st` 仍可使用；内部会转换为 `--subtitle-timeline`。
- 原版凭证文件 `~/.bilibili-cli/credential.json` 会在首次运行时自动迁移到 `~/.config/bili-cli/`。
- `--subtitle-timeline` 没有单字符 shorthand，这是 pflag 的限制。

## 已知限制

- B 站风控可能导致 `-352` 或 HTTP 412；请降低频率、登录后重试，或更换网络。
- 未登录时评论接口通常只返回少量热门评论；登录后可获取更多。
- Chrome 127+ 在 Windows 上可能使用 App-Bound 加密（`v20`），此类 Cookie 无法本地解密；请使用 `--cookie` 或 `bili login`。
- 未实现 Cookie 自动刷新（`ac_time_value` 会保存但不使用）。
- 收藏夹删除只会删除收藏夹本身，不会删除其中的视频（B 站行为）。
- 收藏夹封面通过 URL 设置，不提供图片上传；封面会经过 B 站审核。
- 批量添加视频是逐个请求（B 站没有批量 add 接口），大量视频时耗时较长。
- 私信仅支持发送文本，不支持图片、表情、撤回和已读回执；系统通知以“系统会话”形式列出，具体内容用 `bili pm <ID>` 查看。
- 创作中心投稿为单文件上传，封面由 B 站自动截取；不支持多P、上传自定义封面、字幕和定时发布。
- `creator-edit` 默认保留原稿件的版权/转载/可见性等设置；多P稿件需要 `--from-json` 提供完整 `videos`（含 filename）。
- 稿件删除不可恢复，命令会要求确认。
- 弹幕仅拉取 XML 实时弹幕池，不含历史弹幕池和发送弹幕。
- 视频下载暂不提供清晰度手动选择，默认最高可用 AVC/最高码率；DASH 合并依赖 ffmpeg。
- 封面是独立图片文件；不嵌入视频、不下载弹幕/字幕。
- 下载为顺序执行（不并发），插入限速后总耗时较长；大量下载可能触发 B 站 412，建议分批并使用增量续传。
- 下载状态按来源目录保存；删除状态文件后仍会按文件名中的 `[BV号]` 去重，`--force` 可强制重下。
- 仅覆盖 Web 端 UGC 接口；番剧、直播等未实现。

## 开发

```bash
gofmt -l -w .
go vet ./...
go test ./...
go build -o bin/bili.exe .    # Windows；其他平台去掉 .exe
```

目录：

```
├── main.go
├── internal/
│   ├── auth/       # 凭证、浏览器 Cookie、扫码登录
│   ├── biliapi/    # HTTP、WBI、接口封装与数据模型
│   └── cli/        # cobra 命令、输出 schema、表格、音频
├── assets/         # 应用图标、横幅与生成脚本
├── skills/bili-cli/SKILL.md
├── SCHEMA.md
└── rsrc_windows_*.syso
```

交叉编译：

```bash
GOOS=linux   GOARCH=amd64 go build ./...
GOOS=darwin  GOARCH=arm64 go build ./...
```

## 许可证

Apache-2.0。本项目基于 [jackwener/bilibili-cli](https://github.com/jackwener/bilibili-cli)（Apache-2.0）重写，感谢原作者。

本项目与 Bilibili 官方无关。请遵守 B 站服务条款，控制请求频率。
