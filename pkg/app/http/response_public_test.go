package http

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
)

func TestPublicMessageHidesInternals(t *testing.T) {
	t.Parallel()
	internal := errcode.New(errors.New("dial tcp 10.0.1.5:3306: secret detail"))
	if got := publicMessage(internal, http.StatusInternalServerError); got != "Internal Server Error" {
		t.Fatalf("5xx message = %q", got)
	}
	bad := errcode.New(errcode.NewCode(errcode.CodeInvalidArgument))
	got := publicMessage(bad, http.StatusBadRequest)
	if strings.Contains(got, "StackTrace") || strings.Contains(got, "goroutine") {
		t.Fatalf("4xx message leaks stack: %q", got)
	}
}
