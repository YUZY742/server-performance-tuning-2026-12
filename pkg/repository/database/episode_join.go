package database

// 基礎課題 #2 の検証用 (usecase/episode_variants.go の join)。検証が終わったら消す。

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
	"github.com/aws/aws-xray-sdk-go/xray"
)

func (e *Episode) ListWithParents(ctx context.Context, params *repository.ListEpisodesParams) (entity.Episodes, entity.SeriesMulti, entity.Seasons, error) {
	ctx, seg := xray.BeginSubsegment(ctx, "database.Episode#ListWithParents")
	defer seg.Close(nil)

	clauses := make([]string, 0, 2)
	args := make([]any, 0, 2)
	if params.SeasonID != "" {
		clauses = append(clauses, "e.seasonID = ?")
		args = append(args, params.SeasonID)
	}
	if params.SeriesID != "" {
		clauses = append(clauses, "e.seriesID = ?")
		args = append(args, params.SeriesID)
	}
	var whereClause string
	if len(clauses) != 0 {
		whereClause = "WHERE " + strings.Join(clauses, " AND ")
	}

	query := fmt.Sprintf(`SELECT
  e.episodeID, e.seasonID, e.seriesID, e.displayName, e.description, e.imageURL, e.displayOrder,
  s.seasonID, s.seriesID, s.displayName, s.imageURL, s.displayOrder,
  r.seriesID, r.displayName, r.description, r.imageURL, r.genreID
FROM episodes e
LEFT JOIN seasons s ON s.seasonID = e.seasonID
JOIN series r ON r.seriesID = e.seriesID
%s ORDER BY e.displayOrder LIMIT %d OFFSET %d`, whereClause, params.Limit, params.Offset)

	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, nil, errcode.New(err)
	}
	defer rows.Close()

	var (
		episodes   entity.Episodes
		seriesList entity.SeriesMulti
		seasons    entity.Seasons
		seenSeries = map[string]bool{}
		seenSeason = map[string]bool{}
	)
	for rows.Next() {
		ep := &entity.Episode{}
		r := &entity.Series{}
		var (
			sID, sSeriesID, sName, sImage sql.NullString
			sOrder                        sql.NullInt32
		)
		if err := rows.Scan(
			&ep.ID, &ep.SeasonID, &ep.SeriesID, &ep.DisplayName, &ep.Description, &ep.ImageURL, &ep.DisplayOrder,
			&sID, &sSeriesID, &sName, &sImage, &sOrder,
			&r.ID, &r.DisplayName, &r.Description, &r.ImageURL, &r.GenreID,
		); err != nil {
			return nil, nil, nil, errcode.New(err)
		}
		episodes = append(episodes, ep)
		if !seenSeries[r.ID] {
			seenSeries[r.ID] = true
			seriesList = append(seriesList, r)
		}
		if sID.Valid && !seenSeason[sID.String] {
			seenSeason[sID.String] = true
			seasons = append(seasons, &entity.Season{
				ID: sID.String, SeriesID: sSeriesID.String, DisplayName: sName.String,
				ImageURL: sImage.String, DisplayOrder: sOrder.Int32,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, errcode.New(err)
	}
	return episodes, seriesList, seasons, nil
}
