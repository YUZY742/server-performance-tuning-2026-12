package app

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	apphttp "github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/app/http"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/config"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/db"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/log"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/repository/database"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/usecase"
	"github.com/kelseyhightower/envconfig"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
)

type App struct {
	logger         *zap.Logger
	Level          string `default:"debug"`
	Environment    string `default:"local"`
	Port           int    `default:"8080"`
	DbSecretName   string
	ValkeyEndpoint string
	// 外部サービス (広告 / 視聴数 / おすすめ) のエンドポイント。ENV_EXTERNALAPIENDPOINT で渡す
	ExternalAPIEndpoint string
}

func New() (App, error) {
	const envPrefix = "ENV"
	app := App{}
	err := envconfig.Process(envPrefix, &app)
	return app, err
}

func (a *App) Run() (err error) {
	return a.runWithContext(context.Background())
}

func (a *App) runWithContext(ctx context.Context) (err error) {
	ctx, cancel := signal.NotifyContext(
		ctx,
		syscall.SIGTERM,
		syscall.SIGINT,
	)
	defer cancel()

	group, gCtx := errgroup.WithContext(ctx)

	a.logger, err = log.NewLogger(a.Level)
	if err != nil {
		return err
	}
	defer a.logger.Sync()

	cfg, err := config.NewConfig(a.Environment, a.DbSecretName, a.ValkeyEndpoint, a.ExternalAPIEndpoint)
	if err != nil {
		return err
	}

	a.logger.Info("starting tracing config...", zap.Bool("enabled", cfg.TraceConfig.EnableTracing))
	if cfg.TraceConfig.EnableTracing {
		err := config.ConfigureTraceProvider(a.logger)
		if err != nil {
			return err
		}
	}

	a.logger.Info("starting mysql connecting...", zap.Any("config", cfg.DBConfig))
	mysql, err := db.NewMySQL(cfg.DBConfig)
	if err != nil {
		return err
	}

	a.logger.Info("starting valkey connecting...", zap.String("endpoint", cfg.ValkeyEndpoint))

	// NOTE: valkeyクライアントのサンプル実装
	valkey, err := db.NewValkeyClient(cfg.ValkeyEndpoint)
	if err != nil {
		return err
	}

	a.logger.Info("external api endpoint", zap.String("endpoint", cfg.ExternalAPIEndpoint))
	externalClient := external.NewHTTPClient(cfg.ExternalAPIEndpoint)

	database := &repository.Database{
		Episode:        database.NewEpisode(mysql),
		Series:         database.NewSeries(mysql),
		Season:         database.NewSeason(mysql),
		Genre:          database.NewGenre(mysql),
		ViewingHistory: database.NewViewingHistory(mysql),
	}
	uc := usecase.NewUsecase(database, valkey, externalClient).WithLogger(a.logger)

	service := apphttp.NewService(uc, a.logger)
	params := &apphttp.ServerParams{
		Port:    a.Port,
		Logger:  a.logger,
		Service: service,
	}
	server := apphttp.NewServer(params)

	group.Go(func() error {
		return server.ListenAndServe()
	})

	a.logger.Info("Starting server...", zap.Any("config", a))

	<-gCtx.Done()
	err = server.Shutdown(context.Background())
	// 裏で送っている途中の閲覧イベントを待つ (最大 10 秒)
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if cerr := uc.Close(closeCtx); cerr != nil {
		a.logger.Error("usecase close", zap.Error(cerr))
	}
	closeCancel()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	a.logger.Info("Shutdown...")
	err = group.Wait()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		a.logger.Info("Received error", zap.Error(err))
		return err
	}

	return nil
}
