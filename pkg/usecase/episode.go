package usecase

import (
	"context"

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

	params := &repository.ListEpisodesParams{
		Limit:    req.Limit,
		Offset:   req.Offset,
		SeasonID: req.SeasonID,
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

	// 閲覧イベントはレスポンスに使わないので、待たずに裏で送る (基礎課題 #4)
	u.events.Send(ctx, episodeIDs)

	resp := &ListEpisodesResponse{
		Episodes: episodes,
		Series:   series,
		Seasons:  seasons,
	}
	sanitizeListEpisodes(resp)
	return resp, nil
}
