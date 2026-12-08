# Structured Output Schema

`bili` 的 `--json` / `--yaml` 使用统一信封，`schema_version` 当前为 `"1"`。

## 成功

```yaml
ok: true
schema_version: "1"
data: ...
```

## 失败

```yaml
ok: false
schema_version: "1"
error:
  code: not_authenticated
  message: 未登录，请运行 bili login
```

进程退出码：成功 `0`，失败 `1`。

## 输出选择

- `--json`：严格 JSON
- `--yaml`：YAML（对 Agent 更省 token）
- 非 TTY stdout：默认 YAML
- `OUTPUT=yaml|json|rich|auto`：覆盖默认
- `OUTPUT=rich`：强制人类可读表格

## 错误码

| code | 含义 |
| --- | --- |
| `invalid_input` | 参数、BV 号、UID 等输入非法 |
| `not_authenticated` | 未登录或登录过期 |
| `permission_denied` | 凭证缺少写权限，或账号权限不足 |
| `not_found` | 视频/用户/收藏夹等不存在 |
| `rate_limited` | 触发 B 站风控或频率限制（HTTP 412/429 等） |
| `network_error` | 网络错误、超时、DNS/代理问题 |
| `upstream_error` | B 站返回的其他错误（含 -352 风控） |
| `internal_error` | 本地处理失败 |

## 主要 payload

### status

```yaml
authenticated: true
user:
  id: "946974"
  name: 影视飓风
  username: 影视飓风
  level: 6
  coins: 0
  sign: ""
  vip: {status: 1, type: 2, label: 大会员}
```

### user / whoami

```yaml
user: {...}          # 同上
relation:
  following: 688
  follower: 19267551
```

### video

```yaml
video:
  id: BV1GJ411x7h7
  bvid: BV1GJ411x7h7
  aid: 80433022
  title: ...
  description: ...
  duration_seconds: 213
  duration: "03:33"
  url: https://www.bilibili.com/video/BV1GJ411x7h7
  owner: {id: "486906719", name: 索尼音乐中国}
  stats: {view: 109353814, danmaku: 152965, like: 2998521, coin: 1302935, favorite: 1577985, share: 512796}
  category: {id: 193, name: MV, v2_id: 2017, v2_name: ""}
tags:
  - {id: 15223081, name: "Never Gonna Give You Up", type: "", url: ""}
subtitle:
  available: true
  format: timeline      # plain | timeline | srt
  text: "纯文本字幕"
  items:
    - {from: 0.0, to: 1.5, content: "第一句"}
ai_summary: "..."
comments:
  - id: "123"
    author: {id: "42", name: 用户}
    message: "..."
    like: 10
    reply_count: 2
related: [video...]
warnings:
  - {code: subtitle_login_required, message: 该视频字幕需要登录后获取}
```

即使没有请求字幕/评论，`video` 也会返回空数组，方便固定解析。

### 列表命令

- `hot` → `{items: [video...], page, count}`
- `rank` → `{items: [video...], day, count, zone, zone_name}`
- `zones` → `[{id, name, slug}...]`
- `region` → `{zone, zone_name, page, count, items: [video...]}`
- `danmaku` → `{bvid, cid, part, total, count, items: [danmaku...]}`
- `dynamic-show` → `{item: dynamic}`
- `search` → `[user...]` 或 `[video...]`
- `user-videos` → `[video...]`
- `favorites` → `[{id, title, media_count, privacy, default}...]`；`favorites <id>` → `{folder_id, page, page_size, keyword, order, tid, has_more, items: [media...]}`
- `favorites info` → 收藏夹元数据
- `favorites ids` → `[{id, type, bvid}...]`
- `favorites collected` → `{page, total, items: [folder...]}`
- `following` / `fans` → `{page, total, items: [user...]}`
- `history` → `{page, count, items: [history_item...]}`
- `watch-later` → `{count, items: [video...]}`
- `feed` → `{items: [dynamic...], next_offset}`
- `my-dynamics` → `{offset, next_offset, items: [dynamic...]}`
- `messages` → `{type, items: [message...], next: {id, time, is_end}}`
- `unread` → `{reply, at, like, system, up, coin, danmaku, favorite, recv_reply, recv_like}`
- `pm` / `system` → `{type, sessions: [session...], has_more}`
- `pm <UID>` → `{talker_id, name, session_type, has_more, messages: [im_message...]}`
- `creator` → `{stats: {...}}`
- `creator-videos` → `{page, count, total, items: [creator_video...]}`

### 写操作

```yaml
success: true
action: like          # like | unlike | coin | triple | favorite | unfavorite |
                      # favorite_folder_create | favorite_folder_edit | favorite_folder_delete |
                      # favorite_resource_add | favorite_resource_delete | favorite_resource_clean |
                      # favorite_resource_move | favorite_resource_copy |
                      # follow | unfollow | comment_like | comment_unlike |
                      # comment_reply | dynamic_like | dynamic_unlike |
                      # watch_later_add | watch_later_remove | watch_later_clear |
                      # history_delete | history_clear | pm_send |
                      # creator_edit | creator_delete | creator_upload |
                      # dynamic_post | dynamic_delete | logout
bvid: BV1GJ411x7h7
undo: false
```

`triple` 额外返回：

```yaml
result: {like: true, coin: true, favorite: true}
```

### danmaku

```yaml
bvid: BV1GJ411x7h7
cid: 137649199
part: 1
total: 1200
count: 200
items:
  - time: 1.5
    time_text: "00:01"
    mode: 1
    mode_text: 滚动
    font_size: 25
    color: 16777215
    color_hex: "#FFFFFF"
    ctime: 1700000000
    author_hash: abcdef
    id: "29950852386521095"
    text: "..."
```

### messages / unread

```yaml
type: reply
items:
  - id: 9
    type: reply
    author: {id: "7", name: 用户}
    title: "..."
    text: "..."
    uri: https://...
    time: "2026-12-07T00:00:00"
    time_label: "12-07 00:00"
    business: 评论
    subject_id: 1
    root_id: 2
    source_id: 3
    target_id: 4
    count: 1
next: {id: 8, time: 1700000001, is_end: false}
```

### pm / system

```yaml
type: 4
sessions:
  - id: 7
    name: 用户昵称
    type: 1
    type_name: 用户
    system_msg_type: 0
    unread: 2
    last_message: "..."
    last_time: "2026-12-07T00:00:00"
    last_timestamp: 1700000000
has_more: false
```

私信记录：

```yaml
talker_id: 7
name: 用户昵称
session_type: 1
has_more: false
messages:
  - seqno: 1
    sender_id: 7
    from_me: false
    type: 1
    type_name: 文本
    text: "..."
    time: "2026-12-07T00:00:00"
    time_label: "12-07 00:00"
    timestamp: 1700000000
```

### creator

```yaml
stats:
  total_click: 100
  total_fans: 50
  total_like: 20
  total_coin: 10
  total_favorite: 5
  total_share: 4
  total_reply: 3
  total_danmaku: 2
  total_elec: 1
  inc_click: 8
  inc_fans: 6
  inc_like: 4
  inc_coin: 3
  inc_favorite: 2
  inc_share: 1
  inc_reply: 1
  inc_danmaku: 1
  inc_elec: 1
```

`creator-videos` items:

```yaml
- id: BV1...
  bvid: BV1...
  aid: 123
  title: ...
  state: 0
  state_desc: 已通过
  duration_seconds: 60
  duration: "01:00"
  pubdate: "2026-12-07T00:00:00"
  play: 10
  like: 2
  coin: 1
  favorite: 1
  share: 1
  reply: 1
  danmaku: 1
  url: https://www.bilibili.com/video/BV1...
```

### creator-edit dry-run

```yaml
dry_run: true
payload:
  aid: 123
  videos: [{filename: "...", title: "...", desc: "", cid: 456}]
  title: "..."
  tag: "..."
  tid: 21
  # 其余版权/转载/可见性等字段沿用原稿件
```

### download

```yaml
source: 收藏夹 测试收藏 (123)
output_dir: downloads/favorites/测试收藏 (123)
selected: 2
downloaded:
  - downloads/favorites/测试收藏 (123)/标题 [BV1xxxxxxxxx].mp4
covers:
  - downloads/favorites/测试收藏 (123)/标题 [BV1xxxxxxxxx].cover.jpg
skipped: 0
unavailable: []
failed: []
```

`unavailable` 记录付费/充电/大会员视频（仅返回预览或无法获取视频流）等无权下载的条目；它们不会让命令以失败退出。无音轨视频会正常下载为无声 MP4。

增量状态统一保存在 `-o` 输出根目录的 `.bili-cli-download.json`，按 `up/...`、`favorites/...`、`season/...` 分组。

`download --dry-run`：

```yaml
dry_run: true
source: 视频 BV1xxxxxxxxx
output_dir: downloads/up/UP名 (123)
selected: 1
skipped: 0
items:
  - bvid: BV1xxxxxxxxx
    title: 标题
    published_at: "2026-12-07T00:00:00"
    path: downloads/up/UP名 (123)/标题 [BV1xxxxxxxxx].mp4
    cover_path: downloads/up/UP名 (123)/标题 [BV1xxxxxxxxx].cover.jpg
```

多P视频会输出到 `output_dir/<标题> [BV号>/` 子目录，分P为 `P1 ...`、`P2 ...`，封面为子目录内 `cover.*`。对于只拿到 BV 列表、尚未展开分P的 UP/收藏夹 dry-run，`path` 是单文件预测路径；实际下载时会按分P展开到子目录。

### audio（使用 --json/--yaml 时）

```yaml
title: ...
bvid: BV1GJ411x7h7
output_dir: /tmp/bili-cli/...
segment: 25
segments: 9
files: [...]
bytes: 12345678
```

`--no-split` 时返回 `{title, bvid, file, bytes}`。
