package usecase

import (
	"context"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/aws/aws-xray-sdk-go/xray"
)

type BatchGetViewingHistoriesRequest struct {
	UserID     string   `validate:"required"`
	EpisodeIDs []string `validate:"required"`
}

type BatchGetViewingHistoriesResponse struct {
	ViewingHistories entity.ViewingHistories
}

func (u *UsecaseImpl) BatchGetViewingHistories(ctx context.Context, req *BatchGetViewingHistoriesRequest) (*BatchGetViewingHistoriesResponse, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "usecase.UsecaseImpl#BatchGetViewingHistories")
	defer seg.Close(nil)

	if err := u.validate.Struct(req); err != nil {
		return nil, errcode.New(err)
	}

	// 1 件ずつ Get せず、IN でまとめて取る (#2 と同じ N+1 の解消)。
	// 従来どおり、要求された順に並べ、履歴が無いエピソードは空の履歴で埋める。
	found, err := u.db.ViewingHistory.BatchGet(ctx, req.EpisodeIDs, req.UserID)
	if err != nil {
		return nil, errcode.New(err)
	}
	byEpisode := make(map[string]*entity.ViewingHistory, len(found))
	for _, h := range found {
		byEpisode[h.EpisodeID] = h
	}
	viewingHistories := make(entity.ViewingHistories, 0, len(req.EpisodeIDs))
	for _, id := range req.EpisodeIDs {
		if h, ok := byEpisode[id]; ok {
			viewingHistories = append(viewingHistories, h)
			continue
		}
		viewingHistories = append(viewingHistories, &entity.ViewingHistory{})
	}

	return &BatchGetViewingHistoriesResponse{ViewingHistories: viewingHistories}, nil
}
