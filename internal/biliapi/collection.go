package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// FavoriteFolders lists the logged-in user's favorite folders.
func (c *Client) FavoriteFolders(ctx context.Context, mid int64) ([]FavoriteFolder, error) {
	if mid <= 0 {
		return nil, NewError(KindNotAuthenticated, "无法确定当前用户 UID，请重新登录")
	}
	data, err := c.Get(ctx, "/x/v3/fav/folder/created/list-all", map[string]string{
		"up_mid":       strconv.FormatInt(mid, 10),
		"web_location": "333.1387",
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		List []struct {
			ID         flexInt64 `json:"id"`
			Title      string    `json:"title"`
			MediaCount flexInt64 `json:"media_count"`
			Attr       flexInt64 `json:"attr"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析收藏夹列表失败: %v", err).Wrap(err)
	}
	out := make([]FavoriteFolder, 0, len(payload.List))
	for _, f := range payload.List {
		attr := int(f.Attr)
		out = append(out, FavoriteFolder{
			ID:         f.ID.Int64(),
			Title:      f.Title,
			MediaCount: int(f.MediaCount),
			Privacy:    attr & 1,
			Default:    (attr>>1)&1 == 0,
		})
	}
	return out, nil
}

// FavoriteFolderInfo fetches one folder's metadata.
func (c *Client) FavoriteFolderInfo(ctx context.Context, mediaID int64) (*FavoriteFolderInfo, error) {
	if mediaID <= 0 {
		return nil, NewError(KindInvalidInput, "无效的收藏夹 ID: %d", mediaID)
	}
	data, err := c.Get(ctx, "/x/v3/fav/folder/info", map[string]string{
		"media_id": strconv.FormatInt(mediaID, 10),
	})
	if err != nil {
		return nil, err
	}
	var raw struct {
		ID         flexInt64 `json:"id"`
		FID        flexInt64 `json:"fid"`
		Mid        flexInt64 `json:"mid"`
		Title      string    `json:"title"`
		Cover      string    `json:"cover"`
		Intro      string    `json:"intro"`
		Attr       flexInt64 `json:"attr"`
		MediaCount flexInt64 `json:"media_count"`
		FavState   flexInt64 `json:"fav_state"`
		LikeState  flexInt64 `json:"like_state"`
		CTime      flexInt64 `json:"ctime"`
		MTime      flexInt64 `json:"mtime"`
		Upper      struct {
			Name string `json:"name"`
		} `json:"upper"`
		CntInfo struct {
			Collect flexInt64 `json:"collect"`
			Play    flexInt64 `json:"play"`
			ThumbUp flexInt64 `json:"thumb_up"`
			Share   flexInt64 `json:"share"`
		} `json:"cnt_info"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析收藏夹信息失败: %v", err).Wrap(err)
	}
	if raw.ID.Int64() == 0 {
		return nil, NewError(KindNotFound, "收藏夹不存在: %d", mediaID)
	}
	attr := int(raw.Attr)
	return &FavoriteFolderInfo{
		ID:         raw.ID.Int64(),
		FID:        raw.FID.Int64(),
		Mid:        raw.Mid.Int64(),
		Title:      raw.Title,
		Cover:      raw.Cover,
		Intro:      raw.Intro,
		Attr:       attr,
		Privacy:    attr & 1,
		Default:    (attr>>1)&1 == 0,
		MediaCount: int(raw.MediaCount),
		FavState:   int(raw.FavState),
		LikeState:  int(raw.LikeState),
		UpperName:  raw.Upper.Name,
		CTime:      raw.CTime.Int64(),
		MTime:      raw.MTime.Int64(),
		Collect:    raw.CntInfo.Collect.Int64(),
		Play:       raw.CntInfo.Play.Int64(),
		ThumbUp:    raw.CntInfo.ThumbUp.Int64(),
		Share:      raw.CntInfo.Share.Int64(),
	}, nil
}

// FavoriteContent fetches one page of a favorite folder.
func (c *Client) FavoriteContent(ctx context.Context, mediaID int64, page int) (*FavoritePage, error) {
	return c.FavoriteContentFiltered(ctx, mediaID, FavoriteContentOptions{Page: page, PageSize: 20})
}

// FavoriteContentFiltered fetches a folder page with search/sort/scope options.
func (c *Client) FavoriteContentFiltered(ctx context.Context, mediaID int64, opts FavoriteContentOptions) (*FavoritePage, error) {
	if mediaID <= 0 {
		return nil, NewError(KindInvalidInput, "无效的收藏夹 ID: %d", mediaID)
	}
	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}
	if opts.PageSize > 20 {
		opts.PageSize = 20
	}
	params := map[string]string{
		"media_id": strconv.FormatInt(mediaID, 10),
		"pn":       strconv.Itoa(opts.Page),
		"ps":       strconv.Itoa(opts.PageSize),
		"platform": "web",
	}
	if strings.TrimSpace(opts.Keyword) != "" {
		params["keyword"] = strings.TrimSpace(opts.Keyword)
	}
	if strings.TrimSpace(opts.Order) != "" {
		params["order"] = strings.TrimSpace(opts.Order)
	}
	if opts.Scope == 1 {
		params["type"] = "1"
	} else {
		params["type"] = "0"
	}
	if opts.TID > 0 {
		params["tid"] = strconv.FormatInt(opts.TID, 10)
	}
	data, err := c.Get(ctx, "/x/v3/fav/resource/list", params)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Medias []struct {
			ID       flexInt64 `json:"id"`
			BVID     string    `json:"bvid"`
			Title    string    `json:"title"`
			Duration flexInt64 `json:"duration"`
			Attr     flexInt64 `json:"attr"`
			Cover    string    `json:"cover"`
			FavTime  flexInt64 `json:"fav_time"`
			PubTime  flexInt64 `json:"pubtime"`
			Upper    struct {
				Name string `json:"name"`
			} `json:"upper"`
			CntInfo struct {
				Play flexInt64 `json:"play"`
			} `json:"cnt_info"`
		} `json:"medias"`
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析收藏夹内容失败: %v", err).Wrap(err)
	}
	out := &FavoritePage{HasMore: payload.HasMore, Media: make([]FavoriteMedia, 0, len(payload.Medias))}
	for _, m := range payload.Medias {
		attr := int(m.Attr)
		out.Media = append(out.Media, FavoriteMedia{
			AID:      m.ID.Int64(),
			BVID:     m.BVID,
			Title:    m.Title,
			Duration: int(m.Duration),
			Upper:    m.Upper.Name,
			Cover:    m.Cover,
			Play:     m.CntInfo.Play.Int64(),
			Attr:     attr,
			FavTime:  m.FavTime.Int64(),
			PubTime:  m.PubTime.Int64(),
			Invalid:  attr != 0,
		})
	}
	return out, nil
}

// WatchLater fetches the watch-later list.
func (c *Client) WatchLater(ctx context.Context) (*WatchLater, error) {
	data, err := c.Get(ctx, "/x/v2/history/toview", nil)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Count flexInt64 `json:"count"`
		List  []struct {
			BVID     string    `json:"bvid"`
			Title    string    `json:"title"`
			Duration flexInt64 `json:"duration"`
			Owner    struct {
				Name string `json:"name"`
			} `json:"owner"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析稍后再看失败: %v", err).Wrap(err)
	}
	out := &WatchLater{Count: int(payload.Count), Items: make([]WatchLaterItem, 0, len(payload.List))}
	for _, v := range payload.List {
		out.Items = append(out.Items, WatchLaterItem{
			BVID:     v.BVID,
			Title:    v.Title,
			Author:   v.Owner.Name,
			Duration: int(v.Duration),
		})
	}
	return out, nil
}

// History fetches one page of watch history using the cursor endpoint. Page 1
// is the newest; asking for page N walks the cursor N-1 times.
func (c *Client) History(ctx context.Context, page, count int) (*HistoryPage, error) {
	if page <= 0 {
		page = 1
	}
	if page > 50 {
		return nil, NewError(KindInvalidInput, "页码过大（最多 50）")
	}
	if count <= 0 {
		count = 30
	}
	if count > 30 {
		count = 30
	}
	ps := strconv.Itoa(count)

	var cursor struct {
		max      int64
		viewAt   int64
		business string
	}
	var result *HistoryPage
	for p := 1; p <= page; p++ {
		params := map[string]string{
			"ps":       ps,
			"max":      strconv.FormatInt(cursor.max, 10),
			"view_at":  strconv.FormatInt(cursor.viewAt, 10),
			"business": cursor.business,
		}
		data, err := c.Get(ctx, "/x/web-interface/history/cursor", params)
		if err != nil {
			return nil, err
		}
		var payload struct {
			List []struct {
				Title      string    `json:"title"`
				Name       string    `json:"name"`
				AuthorName string    `json:"author_name"`
				Author     string    `json:"author"`
				ViewAt     flexInt64 `json:"view_at"`
				History    struct {
					OID    flexInt64 `json:"oid"`
					BVID   string    `json:"bvid"`
					ViewAt flexInt64 `json:"view_at"`
				} `json:"history"`
				Owner struct {
					Name string `json:"name"`
				} `json:"owner"`
			} `json:"list"`
			Cursor struct {
				Max      flexInt64 `json:"max"`
				ViewAt   flexInt64 `json:"view_at"`
				Business string    `json:"business"`
			} `json:"cursor"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, NewError(KindUpstream, "解析观看历史失败: %v", err).Wrap(err)
		}
		items := make([]HistoryItem, 0, len(payload.List))
		for _, v := range payload.List {
			viewAt := v.History.ViewAt.Int64()
			if viewAt == 0 {
				viewAt = v.ViewAt.Int64()
			}
			title := v.Title
			if title == "" {
				title = v.Name
			}
			author := v.Owner.Name
			if author == "" {
				author = v.AuthorName
			}
			if author == "" {
				author = v.Author
			}
			items = append(items, HistoryItem{
				BVID:   v.History.BVID,
				OID:    v.History.OID.Int64(),
				Title:  title,
				Author: author,
				ViewAt: viewAt,
			})
		}
		hasMore := len(items) > 0 && (payload.Cursor.Max.Int64() != 0 || payload.Cursor.ViewAt.Int64() != 0)
		result = &HistoryPage{Items: items, HasMore: hasMore}
		if p == page {
			break
		}
		if !hasMore {
			result = &HistoryPage{}
			break
		}
		cursor.max = payload.Cursor.Max.Int64()
		cursor.viewAt = payload.Cursor.ViewAt.Int64()
		cursor.business = payload.Cursor.Business
	}
	if result == nil {
		result = &HistoryPage{}
	}
	return result, nil
}

// FavoriteVideo adds or removes a video from a favorite folder.
func (c *Client) FavoriteVideo(ctx context.Context, aid, folderID int64, undo bool) error {
	if aid <= 0 {
		return NewError(KindInvalidInput, "无效的稿件 aid: %d", aid)
	}
	if folderID <= 0 {
		return NewError(KindInvalidInput, "请提供有效的收藏夹 ID")
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	form := map[string]string{
		"rid":      strconv.FormatInt(aid, 10),
		"type":     "2",
		"csrf":     csrf,
		"platform": "web",
	}
	if undo {
		form["del_media_ids"] = strconv.FormatInt(folderID, 10)
	} else {
		form["add_media_ids"] = strconv.FormatInt(folderID, 10)
	}
	_, err = c.PostForm(ctx, "/x/v3/fav/resource/deal", form, requestMeta{
		Referer: videoRefererByAID(aid),
		Origin:  "https://www.bilibili.com",
	})
	return err
}

// AddWatchLater adds a video to the watch-later list.
func (c *Client) AddWatchLater(ctx context.Context, aid int64) error {
	return c.watchLaterAction(ctx, "/x/v2/history/toview/add", aid)
}

// RemoveWatchLater removes a video from the watch-later list.
func (c *Client) RemoveWatchLater(ctx context.Context, aid int64) error {
	return c.watchLaterAction(ctx, "/x/v2/history/toview/del", aid)
}

func (c *Client) watchLaterAction(ctx context.Context, path string, aid int64) error {
	if aid <= 0 {
		return NewError(KindInvalidInput, "无效的稿件 aid: %d", aid)
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, path, map[string]string{
		"aid":  strconv.FormatInt(aid, 10),
		"csrf": csrf,
	}, requestMeta{Referer: videoRefererByAID(aid), Origin: "https://www.bilibili.com"})
	return err
}

// ClearWatchLater empties the watch-later list.
func (c *Client) ClearWatchLater(ctx context.Context) error {
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/v2/history/toview/clear", map[string]string{
		"csrf": csrf,
	}, requestMeta{Referer: webReferer, Origin: "https://www.bilibili.com"})
	return err
}

// DeleteHistory removes one video from the watch history.
func (c *Client) DeleteHistory(ctx context.Context, aid int64) error {
	if aid <= 0 {
		return NewError(KindInvalidInput, "无效的稿件 aid: %d", aid)
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/v2/history/delete", map[string]string{
		"kid":  "archive_" + strconv.FormatInt(aid, 10),
		"csrf": csrf,
	}, requestMeta{Referer: "https://www.bilibili.com/account/history", Origin: "https://www.bilibili.com"})
	return err
}

// ClearHistory empties the watch history.
func (c *Client) ClearHistory(ctx context.Context) error {
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/v2/history/clear", map[string]string{
		"csrf": csrf,
	}, requestMeta{Referer: "https://www.bilibili.com/account/history", Origin: "https://www.bilibili.com"})
	return err
}

// CreateFavoriteFolder creates a favorite folder and returns its id.
func (c *Client) CreateFavoriteFolder(ctx context.Context, title string, private bool) (int64, error) {
	return c.CreateFavoriteFolderFull(ctx, FavoriteFolderOptions{Title: title, Private: private})
}

// CreateFavoriteFolderFull creates a folder with intro and cover.
func (c *Client) CreateFavoriteFolderFull(ctx context.Context, opts FavoriteFolderOptions) (int64, error) {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return 0, NewError(KindInvalidInput, "收藏夹名称不能为空")
	}
	csrf, err := c.csrf()
	if err != nil {
		return 0, err
	}
	privacy := "0"
	if opts.Private {
		privacy = "1"
	}
	form := map[string]string{
		"title": title, "privacy": privacy, "csrf": csrf,
	}
	if strings.TrimSpace(opts.Intro) != "" {
		form["intro"] = strings.TrimSpace(opts.Intro)
	}
	if strings.TrimSpace(opts.Cover) != "" {
		form["cover"] = strings.TrimSpace(opts.Cover)
	}
	data, err := c.PostForm(ctx, "/x/v3/fav/folder/add", form, requestMeta{
		Referer: webReferer, Origin: "https://www.bilibili.com",
	})
	if err != nil {
		return 0, err
	}
	var payload struct {
		ID flexInt64 `json:"id"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return 0, NewError(KindUpstream, "解析收藏夹 ID 失败: %v", err).Wrap(err)
	}
	return payload.ID.Int64(), nil
}

// EditFavoriteFolder renames a folder and changes its privacy.
func (c *Client) EditFavoriteFolder(ctx context.Context, folderID int64, title string, private bool) error {
	privacy := 0
	if private {
		privacy = 1
	}
	return c.EditFavoriteFolderFull(ctx, folderID, FavoriteFolderEditOptions{
		Title: title, Privacy: &privacy,
	})
}

// EditFavoriteFolderFull edits title, intro, cover and visibility.
func (c *Client) EditFavoriteFolderFull(ctx context.Context, folderID int64, opts FavoriteFolderEditOptions) error {
	if folderID <= 0 {
		return NewError(KindInvalidInput, "无效的收藏夹 ID: %d", folderID)
	}
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return NewError(KindInvalidInput, "收藏夹名称不能为空")
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	form := map[string]string{
		"media_id": strconv.FormatInt(folderID, 10),
		"title":    title,
		"csrf":     csrf,
	}
	if opts.Intro != nil {
		form["intro"] = strings.TrimSpace(*opts.Intro)
	}
	if opts.Cover != nil {
		form["cover"] = strings.TrimSpace(*opts.Cover)
	}
	if opts.Privacy != nil {
		form["privacy"] = strconv.Itoa(*opts.Privacy)
	}
	_, err = c.PostForm(ctx, "/x/v3/fav/folder/edit", form, requestMeta{
		Referer: webReferer, Origin: "https://www.bilibili.com",
	})
	return err
}

// DeleteFavoriteFolders removes one or more favorite folders.
func (c *Client) DeleteFavoriteFolders(ctx context.Context, folderIDs []int64) error {
	if len(folderIDs) == 0 {
		return NewError(KindInvalidInput, "请指定要删除的收藏夹 ID")
	}
	ids := make([]string, 0, len(folderIDs))
	for _, id := range folderIDs {
		if id <= 0 {
			return NewError(KindInvalidInput, "无效的收藏夹 ID: %d", id)
		}
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/v3/fav/folder/del", map[string]string{
		"media_ids": strings.Join(ids, ","),
		"csrf":      csrf,
	}, requestMeta{Referer: webReferer, Origin: "https://www.bilibili.com"})
	return err
}

// FavoriteResourceIDs returns every item id in a favorite folder.
func (c *Client) FavoriteResourceIDs(ctx context.Context, mediaID int64) ([]FavoriteResourceRef, error) {
	if mediaID <= 0 {
		return nil, NewError(KindInvalidInput, "无效的收藏夹 ID: %d", mediaID)
	}
	data, err := c.Get(ctx, "/x/v3/fav/resource/ids", map[string]string{
		"media_id": strconv.FormatInt(mediaID, 10),
		"platform": "web",
	})
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID   flexInt64 `json:"id"`
		Type flexInt64 `json:"type"`
		BVID string    `json:"bvid"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析收藏夹内容 ID 失败: %v", err).Wrap(err)
	}
	out := make([]FavoriteResourceRef, 0, len(raw))
	for _, r := range raw {
		out = append(out, FavoriteResourceRef{ID: r.ID.Int64(), Type: int(r.Type), BVID: r.BVID})
	}
	return out, nil
}

// BatchDeleteFavoriteResources removes items from a favorite folder.
func (c *Client) BatchDeleteFavoriteResources(ctx context.Context, mediaID int64, refs []FavoriteResourceRef) error {
	if mediaID <= 0 {
		return NewError(KindInvalidInput, "无效的收藏夹 ID: %d", mediaID)
	}
	resources, err := favoriteResourceString(refs)
	if err != nil {
		return err
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/v3/fav/resource/batch-del", map[string]string{
		"media_id":  strconv.FormatInt(mediaID, 10),
		"resources": resources,
		"csrf":      csrf,
	}, requestMeta{Referer: webReferer, Origin: "https://www.bilibili.com"})
	return err
}

// CleanFavoriteFolder removes invalid items from a folder.
func (c *Client) CleanFavoriteFolder(ctx context.Context, mediaID int64) error {
	if mediaID <= 0 {
		return NewError(KindInvalidInput, "无效的收藏夹 ID: %d", mediaID)
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/v3/fav/resource/clean", map[string]string{
		"media_id": strconv.FormatInt(mediaID, 10),
		"csrf":     csrf,
	}, requestMeta{Referer: webReferer, Origin: "https://www.bilibili.com"})
	return err
}

// MoveFavoriteResources moves items from one folder to another.
func (c *Client) MoveFavoriteResources(ctx context.Context, srcMediaID, dstMediaID int64, refs []FavoriteResourceRef) error {
	return c.favoriteResourceTransfer(ctx, "/x/v3/fav/resource/move", srcMediaID, dstMediaID, refs)
}

// CopyFavoriteResources copies items from one folder to another.
func (c *Client) CopyFavoriteResources(ctx context.Context, srcMediaID, dstMediaID int64, refs []FavoriteResourceRef) error {
	return c.favoriteResourceTransfer(ctx, "/x/v3/fav/resource/copy", srcMediaID, dstMediaID, refs)
}

func (c *Client) favoriteResourceTransfer(ctx context.Context, path string, srcMediaID, dstMediaID int64, refs []FavoriteResourceRef) error {
	if srcMediaID <= 0 || dstMediaID <= 0 {
		return NewError(KindInvalidInput, "源收藏夹和目标收藏夹 ID 必须大于 0")
	}
	if srcMediaID == dstMediaID {
		return NewError(KindInvalidInput, "源收藏夹和目标收藏夹不能相同")
	}
	resources, err := favoriteResourceString(refs)
	if err != nil {
		return err
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, path, map[string]string{
		"src_media_id": strconv.FormatInt(srcMediaID, 10),
		"tar_media_id": strconv.FormatInt(dstMediaID, 10),
		"resources":    resources,
		"csrf":         csrf,
	}, requestMeta{Referer: webReferer, Origin: "https://www.bilibili.com"})
	return err
}

// CollectedFavoriteFolders lists folders created by other users and saved by
// the given user.
func (c *Client) CollectedFavoriteFolders(ctx context.Context, mid int64, page, size int) (*CollectedFolderPage, error) {
	if mid <= 0 {
		return nil, NewError(KindNotAuthenticated, "无法确定当前用户 UID")
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	if size > 70 {
		size = 70
	}
	data, err := c.Get(ctx, "/x/v3/fav/folder/collected/list", map[string]string{
		"up_mid":   strconv.FormatInt(mid, 10),
		"pn":       strconv.Itoa(page),
		"ps":       strconv.Itoa(size),
		"platform": "web",
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Count flexInt64 `json:"count"`
		List  []struct {
			ID         flexInt64 `json:"id"`
			Title      string    `json:"title"`
			Cover      string    `json:"cover"`
			Intro      string    `json:"intro"`
			Attr       flexInt64 `json:"attr"`
			MediaCount flexInt64 `json:"media_count"`
			Upper      struct {
				Name string `json:"name"`
			} `json:"upper"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析收藏的收藏夹失败: %v", err).Wrap(err)
	}
	out := &CollectedFolderPage{Total: payload.Count.Int64(), Items: make([]CollectedFavoriteFolder, 0, len(payload.List))}
	for _, f := range payload.List {
		out.Items = append(out.Items, CollectedFavoriteFolder{
			ID:         f.ID.Int64(),
			Title:      f.Title,
			Cover:      f.Cover,
			Intro:      f.Intro,
			UpperName:  f.Upper.Name,
			MediaCount: int(f.MediaCount),
			Privacy:    int(f.Attr) & 1,
		})
	}
	return out, nil
}

func favoriteResourceString(refs []FavoriteResourceRef) (string, error) {
	if len(refs) == 0 {
		return "", NewError(KindInvalidInput, "请至少指定一个收藏内容")
	}
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref.ID <= 0 {
			return "", NewError(KindInvalidInput, "无效的收藏内容 ID: %d", ref.ID)
		}
		typ := ref.Type
		if typ <= 0 {
			typ = 2
		}
		parts = append(parts, strconv.FormatInt(ref.ID, 10)+":"+strconv.Itoa(typ))
	}
	return strings.Join(parts, ","), nil
}
