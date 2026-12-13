//go:generate mkdir -p mock
//go:generate mockgen -package=mock -source=./usecase.go -destination=./mock/usecase.go

package usecase

import (
	"context"

	"github.com/go-playground/validator/v10"
	"go.opentelemetry.io/otel"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/db"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
)

var (
	_      Usecase = (*UsecaseImpl)(nil)
	tracer         = otel.Tracer("github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/usecase")
)

type Usecase interface {
	ListEpisodes(ctx context.Context, req *ListEpisodesRequest) (*ListEpisodesResponse, error)

	ListSeries(ctx context.Context, req *ListSeriesRequest) (*ListSeriesResponse, error)

	ListSeasons(ctx context.Context, req *ListSeasonsRequest) (*ListSeasonsResponse, error)

	BatchGetViewingHistories(ctx context.Context, req *BatchGetViewingHistoriesRequest) (*BatchGetViewingHistoriesResponse, error)
}

type UsecaseImpl struct {
	db       *repository.Database
	valkey   db.ValkeyClient
	external external.Client
	validate *validator.Validate
	group    *singleflight.Group
	events   *eventSender
}

func NewUsecase(db *repository.Database, valkey db.ValkeyClient, ext external.Client) *UsecaseImpl {
	return &UsecaseImpl{
		db:       db,
		valkey:   valkey,
		external: ext,
		validate: validator.New(),
		group:    &singleflight.Group{},
		events:   newEventSender(ext, zap.NewNop()),
	}
}

// WithLogger は、イベント送信の失敗などを書くロガーを差し替える。
func (u *UsecaseImpl) WithLogger(logger *zap.Logger) *UsecaseImpl {
	u.events.logger = logger
	return u
}

// Close は、裏で送っている途中のイベントを待つ。サーバーを止めるときに呼ぶ。
func (u *UsecaseImpl) Close(ctx context.Context) error {
	return u.events.Close(ctx)
}
