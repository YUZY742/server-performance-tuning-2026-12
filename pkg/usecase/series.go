package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
	"github.com/aws/aws-xray-sdk-go/xray"
)

type ListSeriesRequest struct {
	Limit  int
	Offset int
}

type ListSeriesResponse struct {
	Series entity.SeriesMulti
	Genres entity.Genres
}

func (u *UsecaseImpl) ListSeries(ctx context.Context, req *ListSeriesRequest) (*ListSeriesResponse, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "usecase.UsecaseImpl#ListSeries")
	defer seg.Close(nil)

	key := fmt.Sprintf("%v", req)
	resp := &ListSeriesResponse{}
	// Valkey が落ちていても、外れとして DB から作る (キャッシュの不調で 500 にしない)
	if hit, err := u.valkey.Get(ctx, key, resp); err == nil && hit {
		return resp, nil
	}

	params := &repository.ListSeriesParams{
		Limit:  req.Limit,
		Offset: req.Offset,
	}
	series, err := u.db.Series.List(ctx, params)
	if err != nil {
		return nil, errcode.New(err)
	}

	genreIDs := series.GenreIDs()
	genres, err := u.db.Genre.BatchGet(ctx, genreIDs)
	if err != nil {
		return nil, errcode.New(err)
	}

	resp = &ListSeriesResponse{
		Series: series,
		Genres: genres,
	}
	u.valkey.Set(ctx, key, resp, time.Second*10)
	return resp, nil
}
