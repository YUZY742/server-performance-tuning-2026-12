package usecase

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
)

// eventSender は閲覧イベントをレスポンスと切り離して送る (基礎課題 #4)。
// 資料の答え (goroutine + context.WithoutCancel) に、次の 3 つを足している。
//   - 失敗はログに残す (黙って消さない)
//   - 同時に送る数に上限を置く。あふれたら捨てずに、その場で送る (遅くはなるが消えない)
//   - 終了時 (Close) に、送っている途中のものを待つ
type eventSender struct {
	ext     external.Client
	logger  *zap.Logger
	sem     chan struct{}
	wg      sync.WaitGroup
	timeout time.Duration
}

const (
	eventMaxInFlight = 256
	eventSendTimeout = 3 * time.Second
)

func newEventSender(ext external.Client, logger *zap.Logger) *eventSender {
	return &eventSender{
		ext:     ext,
		logger:  logger,
		sem:     make(chan struct{}, eventMaxInFlight),
		timeout: eventSendTimeout,
	}
}

func (s *eventSender) Send(ctx context.Context, episodeIDs []string) {
	if len(episodeIDs) == 0 {
		return
	}
	ids := append([]string(nil), episodeIDs...)
	// リクエストが終わっても止まらない ctx。待ちすぎないよう上限だけ付ける
	sendCtx := context.WithoutCancel(ctx)

	select {
	case s.sem <- struct{}{}:
	default:
		s.logger.Warn("view events: too many in flight, sending synchronously", zap.Int("limit", cap(s.sem)))
		s.send(sendCtx, ids)
		return
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() { <-s.sem }()
		defer func() {
			if r := recover(); r != nil {
				s.logger.Error("view events: panic", zap.Any("panic", r), zap.Int("episodes", len(ids)))
			}
		}()
		s.send(sendCtx, ids)
	}()
}

func (s *eventSender) send(ctx context.Context, ids []string) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if err := s.ext.SendViewEvents(ctx, ids); err != nil {
		s.logger.Warn("view events: send failed", zap.Int("episodes", len(ids)), zap.Error(err))
	}
}

// Close は送っている途中のイベントを待つ。ctx が切れたら、残りの数をログに残して戻る。
func (s *eventSender) Close(ctx context.Context) error {
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		left := len(s.sem)
		s.logger.Error("view events: shutdown before all events were sent", zap.Int("in_flight", left))
		return fmt.Errorf("view events: %d still in flight: %w", left, ctx.Err())
	}
}
