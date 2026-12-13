package http

import (
	"encoding/json"
	"go.uber.org/zap"
	"net/http"
	"strings"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
)

const (
	keyCacheControl = "Cache-Control"
	keyContentType  = "Content-Type"
	keyVary         = "Vary"
)

const (
	applicationJSON = "application/json"
)

func (s *Service) send(status int, msg interface{}, w http.ResponseWriter, r *http.Request) {
	w.Header().Set(keyVary, "accept,accept-encoding,origin")
	if w.Header().Get(keyCacheControl) == "" {
		w.Header().Set(keyCacheControl, "private,no-store")
	}

	if msg == nil {
		w.WriteHeader(status)
		return
	}

	// JSON を作ってからヘッダーを送る。先に送ると、作るのに失敗しても 200 のまま返ってしまう
	data, err := json.Marshal(msg)
	if err != nil {
		s.Error(err, w, r)
		return
	}
	w.Header().Set(keyContentType, applicationJSON)
	w.WriteHeader(status)
	// 以前はここで JSON を読み戻して作り直していた (normalizeJSON)。
	// キーの並び順が変わるだけで得るものが無く、CPU 5 倍・メモリ確保 60 倍だったので消した。
	w.Write(data)
}

func (s *Service) Error(err error, w http.ResponseWriter, r *http.Request) {
	const internal = 500
	status := httpStatus(err)
	if status >= internal {
		s.logger.Error("Error occurred", zap.Error(err))
	}
	s.sendError(err, status, w, r)
}

func (s *Service) BadRequest(err error, w http.ResponseWriter, r *http.Request) {
	s.sendError(err, http.StatusBadRequest, w, r)
}

// sendError は利用者に見せてよい文だけを返す。スタックトレースや内部のエラー文は出さない (ログには Error で残す)。
func (s *Service) sendError(err error, status int, w http.ResponseWriter, r *http.Request) {
	s.send(status, publicMessage(err, status), w, r)
}

func publicMessage(err error, status int) string {
	if status >= http.StatusInternalServerError {
		return http.StatusText(status)
	}
	msg, _, _ := strings.Cut(err.Error(), "StackTrace:")
	return strings.TrimSuffix(strings.TrimSpace(msg), ":")
}

func httpStatus(err error) int {
	return errcode.HTTPStatus(err)
}

func (s *Service) OK(msg interface{}, w http.ResponseWriter, r *http.Request) {
	s.send(http.StatusOK, msg, w, r)
}
