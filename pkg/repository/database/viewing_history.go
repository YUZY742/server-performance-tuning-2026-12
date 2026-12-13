package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/aws/aws-xray-sdk-go/xray"
)

type ViewingHistory struct {
	db *sql.DB
}

func NewViewingHistory(db *sql.DB) *ViewingHistory {
	return &ViewingHistory{db: db}
}

func (e *ViewingHistory) Get(ctx context.Context, id string, userID string) (*entity.ViewingHistory, error) {
	_, seg := xray.BeginSubsegment(ctx, "database.ViewingHistory#Get")
	defer seg.Close(nil)

	query := `SELECT userID, episodeID, seriesID, seasonID, isWatched, position, duration, lastViewingAt FROM viewingHistories WHERE userID = ? AND episodeID = ?`
	row := e.db.QueryRowContext(ctx, query, userID, id)
	if err := row.Err(); err != nil {
		return nil, errcode.New(err)
	}

	viewingHistory := &entity.ViewingHistory{}
	err := row.Scan(
		&viewingHistory.UserID,
		&viewingHistory.EpisodeID,
		&viewingHistory.SeriesID,
		&viewingHistory.SeasonID,
		&viewingHistory.IsWatched,
		&viewingHistory.Position,
		&viewingHistory.Duration,
		&viewingHistory.LastViewingAt,
	)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, errcode.New(err)
	}

	return viewingHistory, nil
}

func (e *ViewingHistory) BatchGet(ctx context.Context, ids []string, userID string) (entity.ViewingHistories, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "database.ViewingHistory#BatchGet")
	defer seg.Close(nil)

	if len(ids) == 0 {
		return nil, nil
	}

	query := fmt.Sprintf(
		"SELECT userID, episodeID, seriesID, seasonID, isWatched, position, duration, lastViewingAt FROM viewingHistories WHERE userID = ? AND episodeID IN (?%s)",
		strings.Repeat(",?", len(ids)-1),
	)
	args := make([]any, 0, len(ids)+1)
	args = append(args, userID)
	args = append(args, convertStringsToAnys(ids)...)

	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errcode.New(err)
	}
	defer rows.Close()

	var histories entity.ViewingHistories
	for rows.Next() {
		h := &entity.ViewingHistory{}
		if err := rows.Scan(
			&h.UserID,
			&h.EpisodeID,
			&h.SeriesID,
			&h.SeasonID,
			&h.IsWatched,
			&h.Position,
			&h.Duration,
			&h.LastViewingAt,
		); err != nil {
			return nil, errcode.New(err)
		}
		histories = append(histories, h)
	}
	if err := rows.Err(); err != nil {
		return nil, errcode.New(err)
	}
	return histories, nil
}
