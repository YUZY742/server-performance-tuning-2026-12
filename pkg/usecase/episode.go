package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
	"github.com/aws/aws-xray-sdk-go/xray"
	"golang.org/x/sync/errgroup"
)

type ListEpisodesRequest struct {
	Limit    int
	Offset   int
	SeasonID string
	SeriesID string
}

type ListEpisodesResponse struct {
	Episodes entity.Episodes
	Series   entity.SeriesMulti
	Seasons  entity.Seasons
}

func (u *UsecaseImpl) ListEpisodes(ctx context.Context, req *ListEpisodesRequest) (*ListEpisodesResponse, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "usecase.UsecaseImpl#ListEpisodes")
	defer seg.Close(nil)

	// 同じ条件の結果を Valkey に 10 秒置く (基礎課題 #6)。
	// 当たれば DB・外部 API・サニタイズを丸ごと飛ばす。ただし閲覧イベントは毎回送る。
	key := fmt.Sprintf("episodes:%d:%d:%s:%s", req.Limit, req.Offset, req.SeasonID, req.SeriesID)
	cached := &ListEpisodesResponse{}
	if hit, err := u.valkey.Get(ctx, key, cached); err == nil && hit {
		u.events.Send(ctx, cached.Episodes.IDs())
		return cached, nil
	}

	// 外れたときは、同じ key の同時リクエストを 1 本にまとめる (応用課題 #7 の singleflight)。
	// 先頭のリクエストが切れても他を巻き込まないよう、取り消されない ctx で作る。
	v, err, _ := u.group.Do(key, func() (any, error) {
		return u.buildListEpisodes(context.WithoutCancel(ctx), req, key)
	})
	if err != nil {
		return nil, errcode.New(err)
	}
	resp := v.(*ListEpisodesResponse)
	u.events.Send(ctx, resp.Episodes.IDs())
	return resp, nil
}

func (u *UsecaseImpl) buildListEpisodes(ctx context.Context, req *ListEpisodesRequest, key string) (*ListEpisodesResponse, error) {
	params := &repository.ListEpisodesParams{
		Limit:    req.Limit,
		Offset:   req.Offset,
		SeasonID: req.SeasonID,
		SeriesID: req.SeriesID,
	}
	episodes, err := u.db.Episode.List(ctx, params)
	if err != nil {
		return nil, errcode.New(err)
	}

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
		return nil, errcode.New(err)
	}
	seasons, err := u.db.Season.BatchGet(ctx, seasonIDs)
	if err != nil {
		return nil, errcode.New(err)
	}

	episodeIDs := episodes.IDs()

	// 広告・視聴数・おすすめは互いに独立しているので、同時に呼ぶ (基礎課題 #3)
	var (
		ads   []external.Ad
		views []external.View
		recs  []external.Recommendation
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		ads, err = u.external.ListAds(gctx, episodeIDs)
		return err
	})
	g.Go(func() (err error) {
		views, err = u.external.ListViews(gctx, episodeIDs)
		return err
	})
	g.Go(func() (err error) {
		recs, err = u.external.ListRecommendations(gctx, episodeIDs)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, errcode.New(err)
	}
	external.MergeIntoEpisodes(episodes, ads, views, recs)

	resp := &ListEpisodesResponse{
		Episodes: episodes,
		Series:   series,
		Seasons:  seasons,
	}
	sanitizeListEpisodes(resp)
	// 閲覧イベントは呼び出し側で、待たずに裏で送る (基礎課題 #4)
	_ = u.valkey.Set(ctx, key, resp, 10*time.Second)
	return resp, nil
}
