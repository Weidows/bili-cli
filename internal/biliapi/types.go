package biliapi

import "encoding/json"

// Owner is a video author.
type Owner struct {
	Mid  int64  `json:"mid"`
	Name string `json:"name"`
	Face string `json:"face"`
}

// Stat holds video counters.
type Stat struct {
	View     int64 `json:"view"`
	Danmaku  int64 `json:"danmaku"`
	Reply    int64 `json:"reply"`
	Favorite int64 `json:"favorite"`
	Coin     int64 `json:"coin"`
	Share    int64 `json:"share"`
	Like     int64 `json:"like"`
}

// VideoPage is a single part of a multi-part video.
type VideoPage struct {
	CID      int64  `json:"cid"`
	Page     int    `json:"page"`
	Part     string `json:"part"`
	Duration int    `json:"duration"`
}

// VideoDetail is the normalized shape for video view/list endpoints.
type VideoDetail struct {
	BVID      string      `json:"bvid"`
	AID       int64       `json:"aid"`
	CID       int64       `json:"cid"`
	Videos    int         `json:"videos"`
	Title     string      `json:"title"`
	Desc      string      `json:"desc"`
	Duration  int         `json:"duration"`
	Pic       string      `json:"pic"`
	Pubdate   int64       `json:"pubdate"`
	Owner     Owner       `json:"owner"`
	Stat      Stat        `json:"stat"`
	Pages     []VideoPage `json:"pages"`
	Score     float64     `json:"score"`
	TID       int64       `json:"tid"`
	TName     string      `json:"tname"`
	Copyright int64       `json:"copyright"`
	TIDV2     int64       `json:"tid_v2"`
	TNameV2   string      `json:"tname_v2"`
	UGCSeason *UGCSeason  `json:"ugc_season"`
}

// UnmarshalJSON tolerates numeric strings for aid/cid, which Bilibili mixes
// across ranking and space endpoints.
func (v *VideoDetail) UnmarshalJSON(b []byte) error {
	type alias VideoDetail
	aux := struct {
		AID        flexInt64 `json:"aid"`
		CID        flexInt64 `json:"cid"`
		TID        flexInt64 `json:"tid"`
		TIDV2      flexInt64 `json:"tid_v2"`
		TIDV2Alt   flexInt64 `json:"tidv2"`
		TNameV2Alt string    `json:"tnamev2"`
		Copyright  flexInt64 `json:"copyright"`
		*alias
	}{alias: (*alias)(v)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	v.AID = aux.AID.Int64()
	if aux.CID.Int64() != 0 {
		v.CID = aux.CID.Int64()
	}
	v.TID = aux.TID.Int64()
	v.Copyright = aux.Copyright.Int64()
	v.TIDV2 = aux.TIDV2.Int64()
	if v.TIDV2 == 0 {
		v.TIDV2 = aux.TIDV2Alt.Int64()
	}
	if v.TNameV2 == "" {
		v.TNameV2 = aux.TNameV2Alt
	}
	return nil
}

// UserInfo is the normalized user-space profile.
type UserInfo struct {
	Mid          int64
	Name         string
	Sex          string
	Face         string
	Sign         string
	Level        int
	Coins        int
	VipStatus    int
	VipType      int
	IsFollowed   bool
	Follower     int64
	ArchiveCount int64
}

// RelationStat holds following/follower counters.
type RelationStat struct {
	Following int64 `json:"following"`
	Follower  int64 `json:"follower"`
}

// UserVideo is one item from an uploader's video list.
type UserVideo struct {
	BVID     string
	AID      int64
	Title    string
	Author   string
	AuthorID int64
	Duration int
	Play     int64
	Created  int64
	Pic      string
	Desc     string
}

// SearchUser is one user search result.
type SearchUser struct {
	Mid    int64
	Name   string
	Sign   string
	Fans   int64
	Videos int64
}

// SearchVideo is one video search result.
type SearchVideo struct {
	BVID     string
	Title    string
	Author   string
	Duration string
	Play     int64
}

// FavoriteFolder is a favorite list.
type FavoriteFolder struct {
	ID         int64
	Title      string
	MediaCount int
	Privacy    int  // 0 public, 1 private (attr bit 0)
	Default    bool // attr bit 1 == 0
}

// FavoriteMedia is a video inside a favorite list.
type FavoriteMedia struct {
	AID      int64
	BVID     string
	Title    string
	Duration int
	Upper    string
	Cover    string
	Play     int64
	Attr     int
	FavTime  int64
	PubTime  int64
	Invalid  bool
}

// FavoritePage is one page of favorite-list contents.
type FavoritePage struct {
	Media   []FavoriteMedia
	HasMore bool
}

// FollowingUser is one followed uploader.
type FollowingUser struct {
	Mid  int64
	Name string
	Sign string
}

// FollowingPage is one page of the following list.
type FollowingPage struct {
	Items []FollowingUser
	Total int64
}

// HistoryItem is one watch-history entry.
type HistoryItem struct {
	BVID   string
	OID    int64
	Title  string
	Author string
	ViewAt int64
}

// HistoryPage is one page of watch history.
type HistoryPage struct {
	Items   []HistoryItem
	HasMore bool
}

// WatchLaterItem is one watch-later entry.
type WatchLaterItem struct {
	BVID     string
	Title    string
	Author   string
	Duration int
}

// WatchLater is the watch-later list.
type WatchLater struct {
	Count int
	Items []WatchLaterItem
}

// DynamicItem is a normalized dynamic/feed entry.
type DynamicItem struct {
	ID             string
	AuthorName     string
	PublishedAt    int64
	PublishedLabel string
	Title          string
	Text           string
	Type           string
	Like           int64
	Comment        int64
}

// DynamicFeed is one page of a dynamic timeline.
type DynamicFeed struct {
	Items  []DynamicItem
	Offset string
}

// Comment is a normalized video comment.
type Comment struct {
	ID         string
	AuthorID   string
	Author     string
	Message    string
	Like       int64
	ReplyCount int64
}

// SubtitleItem is one subtitle line.
type SubtitleItem struct {
	From    float64 `json:"from"`
	To      float64 `json:"to"`
	Content string  `json:"content"`
}

// SubtitleTrack describes an available subtitle stream.
type SubtitleTrack struct {
	Lan  string
	Lang string
	URL  string
}

// NavData is the logged-in (or anonymous) navigation payload.
type NavData struct {
	IsLogin   bool
	Mid       int64
	Name      string
	Face      string
	Level     int
	Coins     int
	Money     int64
	VipType   int
	VipStatus int
	Following int64
	Follower  int64
}

// AIConclusion is a video AI summary.
type AIConclusion struct {
	Summary string
}

// TripleResult reports which parts of a triple action succeeded.
type TripleResult struct {
	Like     bool
	Coin     bool
	Favorite bool
}

// PlayURL is the best audio stream for a video.
type PlayURL struct {
	URL        string
	BackupURLs []string
	Duration   int
}

// VideoTag is a video tag from /x/tag/archive/tags.
type VideoTag struct {
	ID   int64
	Name string
	Type string
	URL  string
}

// Zone is a legacy top-level video zone (tid).
type Zone struct {
	ID   int64
	Name string
	Slug string
}

// Danmaku is one XML danmaku entry.
type Danmaku struct {
	Time       float64
	Mode       int
	FontSize   int
	Color      int64
	CTime      int64
	Pool       int
	AuthorHash string
	ID         string
	Text       string
}

// MessageItem is one notification-center entry.
type MessageItem struct {
	ID        int64
	Type      string
	UserID    int64
	UserName  string
	Title     string
	Text      string
	URI       string
	Time      int64
	Business  string
	SubjectID int64
	RootID    int64
	SourceID  int64
	TargetID  int64
	Count     int64
}

// MessagePage is one page of notification-center entries.
type MessagePage struct {
	Items    []MessageItem
	NextID   int64
	NextTime int64
	IsEnd    bool
}

// UnreadCounts is the unread counters payload.
type UnreadCounts struct {
	Reply     int64
	At        int64
	Like      int64
	System    int64
	UP        int64
	Coin      int64
	Danmaku   int64
	Favorite  int64
	RecvReply int64
	RecvLike  int64
}

// CreatorStats is the creator-center overview payload.
type CreatorStats struct {
	TotalClick int64
	TotalFans  int64
	TotalLike  int64
	TotalCoin  int64
	TotalFav   int64
	TotalShare int64
	TotalReply int64
	TotalDM    int64
	TotalElec  int64
	IncClick   int64
	IncFans    int64
	IncLike    int64
	IncCoin    int64
	IncFav     int64
	IncShare   int64
	IncReply   int64
	IncDM      int64
	IncElec    int64
}

// CreatorVideo is one submission from the creator center.
type CreatorVideo struct {
	AID           int64
	BVID          string
	TID           int64
	Title         string
	State         int
	StateDesc     string
	Duration      int
	Pubdate       int64
	Play          int64
	Like          int64
	Coin          int64
	Favorite      int64
	Share         int64
	Reply         int64
	Danmaku       int64
	Tag           string
	Desc          string
	Copyright     int
	NoReprint     int
	DescFormatID  int
	Dynamic       string
	Interactive   int
	NoPublic      int
	IsOnlySelf    int
	Cover         string
	Cover43       string
	HumanType2    int64
	Recreate      int
	IsDolby       int
	LosslessMusic int
}

// CreatorVideoPage is one page of creator submissions.
type CreatorVideoPage struct {
	Items []CreatorVideo
	Total int64
}

// CreatorVideoPart is one part of a creator submission.
type CreatorVideoPart struct {
	CID      int64
	Index    int
	Title    string
	Duration int
}

// FavoriteFolderInfo is the metadata for one favorite folder.
type FavoriteFolderInfo struct {
	ID         int64
	FID        int64
	Mid        int64
	Title      string
	Cover      string
	Intro      string
	Attr       int
	Privacy    int
	Default    bool
	MediaCount int
	FavState   int
	LikeState  int
	UpperName  string
	CTime      int64
	MTime      int64
	Collect    int64
	Play       int64
	ThumbUp    int64
	Share      int64
}

// CollectedFavoriteFolder is a folder created by someone else and saved by
// the logged-in user.
type CollectedFavoriteFolder struct {
	ID         int64
	Title      string
	Cover      string
	Intro      string
	UpperName  string
	MediaCount int
	Privacy    int
}

// FavoriteFolderOptions creates a favorite folder.
type FavoriteFolderOptions struct {
	Title   string
	Intro   string
	Cover   string
	Private bool
}

// FavoriteFolderEditOptions edits a favorite folder. A nil Privacy keeps the
// current visibility.
type FavoriteFolderEditOptions struct {
	Title   string
	Intro   *string
	Cover   *string
	Privacy *int
}

// CollectedFolderPage is one page of collected favorite folders.
type CollectedFolderPage struct {
	Items []CollectedFavoriteFolder
	Total int64
}

// FavoriteResourceRef identifies one item inside a favorite folder.
type FavoriteResourceRef struct {
	ID   int64 // video aid, audio auid or season id
	Type int   // 2 video, 12 audio, 21 video collection
	BVID string
}

// FavoriteContentOptions filters a favorite-folder listing.
type FavoriteContentOptions struct {
	Page     int
	PageSize int
	Keyword  string
	Order    string // mtime, view, pubtime
	Scope    int    // 0 current folder, 1 all folders
	TID      int64  // 0 all
}

// MediaStream is one DASH video or audio stream.
type MediaStream struct {
	URL        string
	BackupURLs []string
	Bandwidth  int64
	Codecs     string
	Width      int
	Height     int
	QualityID  int
}

// MediaStreams is the result of resolving playable streams for one part.
type MediaStreams struct {
	Video          *MediaStream
	Audio          *MediaStream
	CombinedURL    string
	CombinedBackup []string
	Duration       int
}

// UGCSeason is the collection attached to a video.
type UGCSeason struct {
	ID       int64              `json:"id"`
	Title    string             `json:"title"`
	Mid      int64              `json:"mid"`
	EpCount  int                `json:"ep_count"`
	Sections []UGCSeasonSection `json:"sections"`
}

// UGCSeasonSection is one section of a UGC season.
type UGCSeasonSection struct {
	ID       int64              `json:"id"`
	Title    string             `json:"title"`
	Episodes []UGCSeasonEpisode `json:"episodes"`
}

// UGCSeasonEpisode is one episode of a UGC season.
type UGCSeasonEpisode struct {
	BVID     string        `json:"bvid"`
	AID      int64         `json:"aid"`
	CID      int64         `json:"cid"`
	Title    string        `json:"title"`
	PageInfo UGCSeasonPage `json:"page"`
	Page     int           `json:"-"`
	Pubdate  int64         `json:"-"`
	Duration int           `json:"-"`
	Pic      string        `json:"-"`
}

func (e *UGCSeasonEpisode) UnmarshalJSON(b []byte) error {
	type alias UGCSeasonEpisode
	aux := struct {
		*alias
		Arc struct {
			Pubdate  flexInt64 `json:"pubdate"`
			Duration flexInt64 `json:"duration"`
			Title    string    `json:"title"`
			Pic      string    `json:"pic"`
		} `json:"arc"`
	}{alias: (*alias)(e)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	e.Pubdate = aux.Arc.Pubdate.Int64()
	e.Page = e.PageInfo.Page
	if e.CID == 0 {
		e.CID = e.PageInfo.CID
	}
	if e.Duration == 0 {
		if aux.Arc.Duration.Int64() != 0 {
			e.Duration = int(aux.Arc.Duration)
		} else {
			e.Duration = e.PageInfo.Duration
		}
	}
	if e.Title == "" {
		e.Title = aux.Arc.Title
	}
	if e.Title == "" {
		e.Title = e.PageInfo.Part
	}
	e.Pic = aux.Arc.Pic
	return nil
}

// UGCSeasonPage is the per-episode page object. It also tolerates a bare page
// number for older payloads.
type UGCSeasonPage struct {
	CID      int64  `json:"cid"`
	Page     int    `json:"page"`
	Part     string `json:"part"`
	Duration int    `json:"duration"`
}

func (p *UGCSeasonPage) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '{' {
		type alias UGCSeasonPage
		return json.Unmarshal(b, (*alias)(p))
	}
	var n int
	if json.Unmarshal(b, &n) == nil {
		p.Page = n
	}
	return nil
}

// SeasonInfo is the metadata for a UGC season.
type SeasonInfo struct {
	ID          int64
	Mid         int64
	Title       string
	Name        string
	Cover       string
	Description string
	Total       int
}
