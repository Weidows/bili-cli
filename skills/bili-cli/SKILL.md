---
name: bili-cli
description: 使用 bili 命令行浏览 B 站视频、UP 主、字幕、评论、弹幕、收藏、历史、动态、消息与创作中心数据，并执行点赞/投币/三连/收藏/评论/关注等操作。适合需要结构化获取 B 站内容的 Agent。
---

# bili-cli

`bili` 是 Bilibili 的终端客户端。优先使用 `--yaml` 输出，便于解析且 token 更省。

## 安装与认证

```bash
go install github.com/weidows/bili-cli@latest
bili login                 # 扫码登录（写操作必需）
bili status --yaml         # 检查登录状态
```

无登录时公开内容仍可用。若环境中已有 `SESSDATA`，可：

```bash
bili --cookie "SESSDATA=...; ..." status --yaml
```

## 输出约定

- 所有命令支持 `--yaml` / `--json`
- 统一信封：`{ok, schema_version, data, error}`
- 非 TTY 默认 YAML
- 失败时退出码为 1，`error.code` 可用于分支处理
- 错误码：`invalid_input`、`not_authenticated`、`permission_denied`、`not_found`、`rate_limited`、`network_error`、`upstream_error`、`internal_error`

## 常用命令

```bash
# 视频信息
bili video BV1xx411c7mD --yaml
bili video BV1xx411c7mD --subtitle-timeline --yaml
bili video BV1xx411c7mD --subtitle-timeline --subtitle-format srt --yaml
bili video BV1xx411c7mD --comments --comments-count 20 --yaml
bili video BV1xx411c7mD --ai --yaml
bili video BV1xx411c7mD --related --yaml
bili video BV1xx411c7mD --tags --yaml
bili danmaku BV1xx411c7mD --max 200 --yaml
bili dynamic-show <动态ID> --yaml

# 用户
bili user 946974 --yaml
bili user "影视飓风" --yaml
bili user-videos 946974 --max 20 --yaml

# 发现 / 分区
bili hot --max 10 --yaml
bili zones --yaml
bili region 动画 --max 10 --yaml
bili rank --zone 动画 --day 3 --max 10 --yaml
bili search "关键词" --type video --max 10 --yaml
bili search "关键词" --type user --max 10 --yaml

# 收藏 / 时间线（需登录）
bili favorites --yaml
bili favorites <ID> --page 1 --yaml
bili favorites <ID> --keyword "关键词" --order view --yaml
bili favorites info <ID> --yaml
bili favorites ids <ID> --yaml
bili favorites collected --yaml
bili favorites create "新收藏夹" --private --intro "简介" --yaml
bili favorites edit <ID> --title "改名" --public --yaml
bili favorites delete <ID> --yes --yaml
bili favorites add <ID> BV1... BV2... --yaml
bili favorites remove <ID> BV1... --yes --yaml
bili favorites move <源ID> <目标ID> BV1... --yaml
bili favorites copy <源ID> <目标ID> BV1... --yaml
bili favorites clean <ID> --yes --yaml
bili following --page 1 --yaml
bili fans --page 1 --yaml
bili history --max 30 --yaml
bili history delete <BV> --yes --yaml
bili history clear --yes --yaml
bili watch-later --yaml
bili watch-later add <BV> --yaml
bili watch-later remove <BV> --yaml
bili watch-later clear --yes --yaml
bili feed --yaml
bili my-dynamics --max 20 --yaml

# 写操作（需登录 + CSRF）
bili like BV1xx411c7mD --yaml
bili coin BV1xx411c7mD --num 2 --yaml
bili triple BV1xx411c7mD --yaml
bili favorite BV1xx411c7mD --folder <收藏夹ID> --yaml
bili comment-like BV1xx411c7mD <评论ID> --yaml
bili comment-reply BV1xx411c7mD <评论ID> "内容" --yaml
bili dynamic-like <动态ID> --yaml
bili follow <UID> --yaml
bili unfollow <UID> --yes --yaml
bili dynamic-post "文本" --yaml
bili dynamic-delete <动态ID> --yes --yaml

# 消息 / 私信 / 创作中心（需登录）
bili unread --yaml
bili messages --type reply --max 20 --yaml
bili system --max 20 --yaml
bili pm --max 20 --yaml
bili pm <UID> --max 20 --yaml
bili pm send <UID> "内容" --yaml
bili creator --yaml
bili creator-videos --max 20 --yaml
bili creator-edit <BV> --title "新标题" --dry-run --yaml
bili creator-edit <BV> --title "新标题" --yaml
bili creator-delete <BV> --yes --yaml
bili creator-upload ./video.mp4 --title "标题" --tag "标签1,标签2" [--push-dynamic] --yes --yaml

# 视频下载（DASH 合并需要 ffmpeg）
bili download video <BV> -o ./downloads --limit-rate 2M --cover --yaml
bili download video <BV> --collection --yaml
bili download favorites <收藏夹ID> -o ./backup --yaml
bili download up <UID|用户名> -o ./downloads --interval 60s --cover --yaml
bili download season <合集ID|合集URL> [--up <UID>] -o ./downloads --yaml
bili download favorites <ID> --since 2026-01-01 --include "教程" --max 10 --dry-run --yaml
bili download up <UID> --max-duration 5m --yaml

# 音频（切分需要 ffmpeg）
bili audio BV1xx411c7mD --no-split -o ./out --yaml
bili audio BV1xx411c7mD --segment 25 -o ./out --yaml
```

## 建议

- 总结视频时优先取字幕：`--subtitle-timeline`；无字幕后考虑 `--ai`，再退到 `--comments` 或 `audio`。
- 用 `--max` / `--page` / `--offset` 控制返回量，避免上下文膨胀。
- `video` 的 `data.warnings` 会说明字幕/AI/评论为何缺失，不要把它当成整体失败。
- 遇到 `rate_limited` 或 `upstream_error`（-352）：降低频率、稍后重试，或先 `bili login`。
- 写操作不可重试；失败时先读取 `error.code`，不要盲目重复调用。
- `bili video` 支持 BV 号、`av` 号、视频 URL 与 `b23.tv` 短链。
- 弹幕默认返回最多 200 条；需要更多时提高 `--max`（上限 10000）。
- `messages` 只支持 reply/at/like 通知；`system` 列出系统通知会话，具体内容用 `bili pm <ID>`。
- 私信只支持文本发送；`creator-upload` 为单文件投稿，封面自动截取，不支持多P/自定义封面/定时发布。
- `creator-delete` 不可恢复；写操作失败时不要盲目重试。
- 批量添加收藏是逐条请求，视频很多时较慢；收藏夹封面只接受 URL。
- `favorites remove/move/copy` 的内容参数支持 BV、av、URL、裸 aid 或 `ID:类型`（2 视频、12 音频、21 合集）。
- 视频下载默认顺序执行并按 `--limit-rate` 限速；`--interval 60s` 可在视频之间等待；增量状态统一在输出根目录的 `.bili-cli-download.json`，按来源目录分组，旧版来源级状态会自动合并删除。
- 批量下载时 stderr 的每一行都带批次进度：`[3/120] ▶ BV…`、`[3/120] ⏳ 等待 20s…`、`[3/120] 下载视频...`、`[3/120] 完成视频: 45.2 MB`；多P视频再叠加 `P2/5`。单个视频下载不显示批次号，stdout 的 JSON/YAML 结果不受影响。
- `--min-duration` / `--max-duration` 按视频总时长筛选，支持 `90s`、`10m`、`1h30m`、`10min`；多P视频按整段总时长判断，时长未知的视频在启用筛选时会被跳过。
- 单P视频直接放在来源目录；多P视频建立 `<标题> [BV号]/` 子目录，分P命名为 `P1 ...`、`P2 ...`，封面为子目录内 `cover.*`。
- `--cover` 下载独立封面图片，不会嵌入视频；单P封面与视频同级，多P封面在视频子目录内。
- 下载 DASH 音视频需要 ffmpeg；未安装会直接报错。
- 无音轨视频会只封装视频流为无声 MP4；付费/充电/大会员视频仅返回预览或无法获取视频流时，会列入 `unavailable` 并跳过，不影响其它视频。

## 完整 schema

见 `SCHEMA.md`。人读文档见 `README.md`。
