package http

import (
	"fmt"
	"net/http"
	"time"

	"github.com/aws/aws-xray-sdk-go/xray"
	"go.uber.org/zap"
)

type ServerParams struct {
	Port    int
	Logger  *zap.Logger
	Service *Service
}

func NewServer(params *ServerParams) *http.Server {
	const compressLevel = 1 // 6 → 1: 実データで CPU 21% 減、サイズは 801 → 850 バイト (+6%)
	mux := http.NewServeMux()
	params.Service.Register(mux)

	var handler http.Handler = mux
	handler = xray.Handler(xray.NewFixedSegmentNamer("wsperf-yuzy742"), handler)
	handler = newCompressor(compressLevel)(handler)
	handler = newCORS(handler)
	return &http.Server{
		Addr:    fmt.Sprintf(":%d", params.Port),
		Handler: handler,
		// 遅い相手や切れない接続に、接続とゴルーチンを握られ続けないための上限
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}
