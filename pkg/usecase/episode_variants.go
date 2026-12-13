package usecase

// 基礎課題 #2 の検証用: ListEpisodes で Series / Season を取る方法を切り替えて測り比べる。
// どれを使うかは ListEpisodesRequest.Variant (クエリ ?variant=) で決める。空なら従来どおり (get)。
// 検証が終わったら、一番効いた方法だけを残してこのファイルは消す。

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/aws/aws-xray-sdk-go/xray"
)

const (
	VariantGet      = "get"      // 従来: for の中で 1 件ずつ Get (N+1)
	VariantBatch    = "batch"    // 資料の答え: ID を集めて BatchGet を 1 回ずつ
	VariantUniq     = "uniq"     // 重複を除いた ID だけ Get (1 シーズン分なら 1 件ずつ)
	VariantJoin     = "join"     // episodes JOIN seasons JOIN series の 1 本の SQL
	VariantMemcache = "memcache" // uniq + アプリのメモリに 60 秒置く
	VariantValkey   = "valkey"   // uniq + Valkey にエンティティ単位で 60 秒置く
)

var episodeVariants = map[string]bool{
	"": true, VariantGet: true, VariantBatch: true, VariantUniq: true,
	VariantJoin: true, VariantMemcache: true, VariantValkey: true,
}

const parentCacheTTL = 60 * time.Second

// loadParents は episodes が属する Series と Season を、指定の方法で取る。
func (u *UsecaseImpl) loadParents(ctx context.Context, variant string, episodes entity.Episodes) (entity.SeriesMulti, entity.Seasons, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "usecase.loadParents#"+variantName(variant))
	defer seg.Close(nil)

	switch variant {
	case VariantBatch:
		return u.parentsBatch(ctx, episodes)
	case VariantUniq:
		return u.parentsUniq(ctx, episodes, u.getSeriesDB, u.getSeasonDB)
	case VariantMemcache:
		return u.parentsUniq(ctx, episodes, u.getSeriesMem, u.getSeasonMem)
	case VariantValkey:
		return u.parentsUniq(ctx, episodes, u.getSeriesValkey, u.getSeasonValkey)
	default:
		return u.parentsGet(ctx, episodes)
	}
}

func variantName(v string) string {
	if v == "" {
		return VariantGet
	}
	return v
}

// get: 従来のコードそのまま (エピソードの数だけ Get)
func (u *UsecaseImpl) parentsGet(ctx context.Context, episodes entity.Episodes) (entity.SeriesMulti, entity.Seasons, error) {
	series := make(entity.SeriesMulti, 0, len(episodes))
	for i := range episodes {
		l, err := u.db.Series.Get(ctx, episodes[i].SeriesID)
		if err != nil {
			continue
		}
		series = append(series, l)
	}
	seasons := make(entity.Seasons, 0, len(episodes))
	for i := range episodes {
		if episodes[i].SeasonID == nil {
			continue
		}
		l, err := u.db.Season.Get(ctx, *episodes[i].SeasonID)
		if err != nil {
			continue
		}
		seasons = append(seasons, l)
	}
	return series, seasons, nil
}

// batch: 資料 p.73 の答え
func (u *UsecaseImpl) parentsBatch(ctx context.Context, episodes entity.Episodes) (entity.SeriesMulti, entity.Seasons, error) {
	seriesIDs := make([]string, 0, len(episodes))
	seasonIDs := make([]string, 0, len(episodes))
	for _, e := range episodes {
		seriesIDs = append(seriesIDs, e.SeriesID)
		if e.SeasonID != nil {
			seasonIDs = append(seasonIDs, *e.SeasonID)
		}
	}
	series, err := u.db.Series.BatchGet(ctx, seriesIDs)
	if err != nil {
		return nil, nil, errcode.New(err)
	}
	seasons, err := u.db.Season.BatchGet(ctx, seasonIDs)
	if err != nil {
		return nil, nil, errcode.New(err)
	}
	return series, seasons, nil
}

type (
	seriesGetter func(ctx context.Context, id string) (*entity.Series, error)
	seasonGetter func(ctx context.Context, id string) (*entity.Season, error)
)

// uniq 系: 重複を除いた ID ごとに 1 回だけ取る。取り方 (DB / メモリ / Valkey) は引数で差し替える。
func (u *UsecaseImpl) parentsUniq(ctx context.Context, episodes entity.Episodes, getSeries seriesGetter, getSeason seasonGetter) (entity.SeriesMulti, entity.Seasons, error) {
	seriesIDs, seasonIDs := uniqueParentIDs(episodes)
	series := make(entity.SeriesMulti, 0, len(seriesIDs))
	for _, id := range seriesIDs {
		s, err := getSeries(ctx, id)
		if err != nil {
			return nil, nil, errcode.New(err)
		}
		series = append(series, s)
	}
	seasons := make(entity.Seasons, 0, len(seasonIDs))
	for _, id := range seasonIDs {
		s, err := getSeason(ctx, id)
		if err != nil {
			return nil, nil, errcode.New(err)
		}
		seasons = append(seasons, s)
	}
	return series, seasons, nil
}

func uniqueParentIDs(episodes entity.Episodes) (seriesIDs, seasonIDs []string) {
	seenSeries := make(map[string]bool, 1)
	seenSeason := make(map[string]bool, 1)
	for _, e := range episodes {
		if e.SeriesID != "" && !seenSeries[e.SeriesID] {
			seenSeries[e.SeriesID] = true
			seriesIDs = append(seriesIDs, e.SeriesID)
		}
		if e.SeasonID != nil && *e.SeasonID != "" && !seenSeason[*e.SeasonID] {
			seenSeason[*e.SeasonID] = true
			seasonIDs = append(seasonIDs, *e.SeasonID)
		}
	}
	return seriesIDs, seasonIDs
}

func (u *UsecaseImpl) getSeriesDB(ctx context.Context, id string) (*entity.Series, error) {
	return u.db.Series.Get(ctx, id)
}

func (u *UsecaseImpl) getSeasonDB(ctx context.Context, id string) (*entity.Season, error) {
	return u.db.Season.Get(ctx, id)
}

// ---- memcache: アプリのメモリに置く (タスクごとに別。台数が増えると当たりにくくなる) ----

type ttlCache[T any] struct {
	mu sync.RWMutex
	m  map[string]ttlEntry[T]
}

type ttlEntry[T any] struct {
	v   T
	exp time.Time
}

func (c *ttlCache[T]) get(id string) (T, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.m[id]
	if !ok || time.Now().After(e.exp) {
		var zero T
		return zero, false
	}
	return e.v, true
}

func (c *ttlCache[T]) set(id string, v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = make(map[string]ttlEntry[T])
	}
	c.m[id] = ttlEntry[T]{v: v, exp: time.Now().Add(parentCacheTTL)}
}

var (
	memSeries ttlCache[*entity.Series]
	memSeason ttlCache[*entity.Season]
)

func (u *UsecaseImpl) getSeriesMem(ctx context.Context, id string) (*entity.Series, error) {
	if v, ok := memSeries.get(id); ok {
		return v, nil
	}
	v, err := u.db.Series.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	memSeries.set(id, v)
	return v, nil
}

func (u *UsecaseImpl) getSeasonMem(ctx context.Context, id string) (*entity.Season, error) {
	if v, ok := memSeason.get(id); ok {
		return v, nil
	}
	v, err := u.db.Season.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	memSeason.set(id, v)
	return v, nil
}

// ---- valkey: エンティティ単位で Valkey に置く (全タスクで共有) ----

func (u *UsecaseImpl) getSeriesValkey(ctx context.Context, id string) (*entity.Series, error) {
	key := fmt.Sprintf("ent:series:%s", id)
	v := &entity.Series{}
	if hit, err := u.valkey.Get(ctx, key, v); err == nil && hit {
		return v, nil
	}
	v, err := u.db.Series.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = u.valkey.Set(ctx, key, v, parentCacheTTL)
	return v, nil
}

func (u *UsecaseImpl) getSeasonValkey(ctx context.Context, id string) (*entity.Season, error) {
	key := fmt.Sprintf("ent:season:%s", id)
	v := &entity.Season{}
	if hit, err := u.valkey.Get(ctx, key, v); err == nil && hit {
		return v, nil
	}
	v, err := u.db.Season.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = u.valkey.Set(ctx, key, v, parentCacheTTL)
	return v, nil
}
