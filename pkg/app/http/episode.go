package http

import (
	"net/http"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/usecase"
)

func (s *Service) listEpisodes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	req := &usecase.ListEpisodesRequest{
		Limit:    QueryIntDefault(r, "limit", 20),
		Offset:   QueryInt(r, "offset"),
		SeasonID: Query(r, "seasonId"),
		SeriesID: Query(r, "seriesId"),
	}
	resp, err := s.usecase.ListEpisodes(ctx, req)
	if err != nil {
		s.Error(err, w, r)
		return
	}
	// CDN (CloudFront) に 60 秒置いてよい (応用課題 #9)。成功のときだけ。エラーは send が private,no-store にする。
	// CloudFront は Origin をキャッシュのキーに入れないので、Origin の有無で中身が変わらないよう
	// Access-Control-Allow-Origin は常に付ける (値は固定の * なので、全員に同じでよい)。
	w.Header().Set(keyCacheControl, episodesCacheControl)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	s.OK(&entity.ListEpisodesResponse{Episodes: resp.Episodes, Series: resp.Series, Seasons: resp.Seasons}, w, r)
}

// episodesCacheControl: CDN の 60 秒に Valkey の 10 秒が重なり、最大で約 70 秒古い一覧が返りうる。
const episodesCacheControl = "public,max-age=60"
