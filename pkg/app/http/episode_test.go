package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/entity"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/usecase"
)

func TestListEpisodes(t *testing.T) {
	tests := []struct {
		name         string
		setup        func(m *mocks)
		expected     *entity.ListEpisodesResponse
		expectedCode int
	}{
		{
			name: "failed to ListEpisodes",
			setup: func(m *mocks) {
				m.uc.EXPECT().ListEpisodes(gomock.Any(), &usecase.ListEpisodesRequest{
					Limit:    10,
					SeasonID: "seasonId",
				}).Return(nil, errcode.NewInternal("error"))
			},
			expectedCode: http.StatusInternalServerError,
		},
		{
			name: "success",
			setup: func(m *mocks) {
				m.uc.EXPECT().ListEpisodes(gomock.Any(), &usecase.ListEpisodesRequest{
					Limit:    10,
					SeasonID: "seasonId",
				}).Return(&usecase.ListEpisodesResponse{
					Episodes: entity.Episodes{{ID: "episodeId"}},
					Series:   entity.SeriesMulti{{ID: "seriesId"}},
					Seasons:  entity.Seasons{{ID: "seasonsID"}},
				}, nil)
			},
			expected: &entity.ListEpisodesResponse{
				Episodes: entity.Episodes{{ID: "episodeId"}},
				Series:   entity.SeriesMulti{{ID: "seriesId"}},
				Seasons:  entity.Seasons{{ID: "seasonsID"}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMocks(t)
			tt.setup(m)

			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/episodes?limit=10&seasonId=seasonId", nil)
			newMux(m).ServeHTTP(w, r)
			res := w.Result()
			if res.StatusCode != http.StatusOK {
				require.Equal(t, tt.expectedCode, res.StatusCode)
				return
			}
			ret := &entity.ListEpisodesResponse{}
			require.NoError(t, json.NewDecoder(w.Body).Decode(&ret))
			require.Equal(t, tt.expected, ret)
		})
	}
}

func TestListEpisodesCacheControl(t *testing.T) {
	t.Run("成功は CDN に置いてよい", func(t *testing.T) {
		m := newMocks(t)
		m.uc.EXPECT().ListEpisodes(gomock.Any(), gomock.Any()).Return(&usecase.ListEpisodesResponse{}, nil)
		w := httptest.NewRecorder()
		newMux(m).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/episodes?limit=10&seasonId=s", nil))
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "public,max-age=60", w.Header().Get("Cache-Control"))
		require.Equal(t, "*", w.Header().Get("Access-Control-Allow-Origin"))
	})
	t.Run("エラーは置かない", func(t *testing.T) {
		m := newMocks(t)
		m.uc.EXPECT().ListEpisodes(gomock.Any(), gomock.Any()).Return(nil, errcode.NewInternal("error"))
		w := httptest.NewRecorder()
		newMux(m).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/episodes?limit=10&seasonId=s", nil))
		require.Equal(t, http.StatusInternalServerError, w.Code)
		require.Equal(t, "private,no-store", w.Header().Get("Cache-Control"))
	})
}

func TestViewingHistoriesNotCacheable(t *testing.T) {
	m := newMocks(t)
	m.uc.EXPECT().BatchGetViewingHistories(gomock.Any(), gomock.Any()).Return(&usecase.BatchGetViewingHistoriesResponse{}, nil)
	w := httptest.NewRecorder()
	newMux(m).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/viewingHistories?userId=u&episodeIds=e1", nil))
	require.Equal(t, "private,no-store", w.Header().Get("Cache-Control"))
}
