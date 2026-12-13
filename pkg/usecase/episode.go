package usecase

import (
	"context"
	"fmt"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
	"github.com/aws/aws-xray-sdk-go/xray"
)

type ListEpisodesRequest struct {
	Limit    int
	Offset   int
	SeasonID string
	SeriesID string
	// Variant は基礎課題 #2 の検証用 (episode_variants.go)。空なら従来どおり。
	Variant string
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
	if !episodeVariants[req.Variant] {
		return nil, errcode.New(fmt.Errorf("unknown variant: %q", req.Variant))
	}

	var (
		episodes entity.Episodes
		series   entity.SeriesMulti
		seasons  entity.Seasons
		err      error
	)
	if req.Variant == VariantJoin {
		episodes, series, seasons, err = u.db.Episode.ListWithParents(ctx, params)
		if err != nil {
			return nil, errcode.New(err)
		}
	} else {
		episodes, err = u.db.Episode.List(ctx, params)
		if err != nil {
			return nil, errcode.New(err)
		}
		series, seasons, err = u.loadParents(ctx, req.Variant, episodes)
		if err != nil {
			return nil, errcode.New(err)
		}
	}

	episodeIDs := episodes.IDs()
	ads, err := u.external.ListAds(ctx, episodeIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	views, err := u.external.ListViews(ctx, episodeIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	recs, err := u.external.ListRecommendations(ctx, episodeIDs)
	if err != nil {
		return nil, errcode.New(err)
	}
	external.MergeIntoEpisodes(episodes, ads, views, recs)

	_ = u.external.SendViewEvents(ctx, episodeIDs)

	resp := &ListEpisodesResponse{
		Episodes: episodes,
		Series:   series,
		Seasons:  seasons,
	}
	sanitizeListEpisodes(resp)
	return resp, nil
}
