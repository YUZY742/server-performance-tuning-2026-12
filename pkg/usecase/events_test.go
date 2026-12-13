package usecase

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/external"
)

type fakeEventClient struct {
	external.Client
	delay time.Duration
	err   error
	sent  atomic.Int32
}

func (f *fakeEventClient) SendViewEvents(ctx context.Context, _ []string) error {
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return ctx.Err()
	}
	f.sent.Add(1)
	return f.err
}

func TestEventSenderDoesNotWaitAndCloseWaits(t *testing.T) {
	t.Parallel()
	ext := &fakeEventClient{delay: 100 * time.Millisecond}
	s := newEventSender(ext, zap.NewNop())

	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	s.Send(ctx, []string{"e1"})
	cancel() // リクエストが終わって ctx が取り消されても、送信は続く
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("Send waited %v; want it to return immediately", d)
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := ext.sent.Load(); got != 1 {
		t.Fatalf("sent = %d, want 1", got)
	}
}

func TestEventSenderLogsFailure(t *testing.T) {
	t.Parallel()
	core, logs := observer.New(zap.WarnLevel)
	ext := &fakeEventClient{err: errors.New("boom")}
	s := newEventSender(ext, zap.New(core))
	s.Send(context.Background(), []string{"e1", "e2"})
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := logs.FilterMessage("view events: send failed").Len(); n != 1 {
		t.Fatalf("failure logs = %d, want 1", n)
	}
}

func TestEventSenderFallsBackToSyncWhenFull(t *testing.T) {
	t.Parallel()
	core, logs := observer.New(zap.WarnLevel)
	ext := &fakeEventClient{delay: 50 * time.Millisecond}
	s := newEventSender(ext, zap.New(core))
	s.sem = make(chan struct{}, 1)
	s.Send(context.Background(), []string{"a"}) // 枠を使う
	s.Send(context.Background(), []string{"b"}) // 枠がないので、その場で送る
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := ext.sent.Load(); got != 2 {
		t.Fatalf("sent = %d, want 2 (nothing dropped)", got)
	}
	if logs.FilterMessage("view events: too many in flight, sending synchronously").Len() != 1 {
		t.Fatal("want a log when falling back to synchronous send")
	}
}
