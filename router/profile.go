package router

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"strconv"
	"time"

	"github.com/roysitumorang/lestari-backend/helper"
)

// ProfileAddress is where pprof listens: PORT_PROFILE on the loopback address, or "" (off) when it isn't set.
func ProfileAddress() (string, error) {
	value := os.Getenv("PORT_PROFILE")
	if value == "" {
		return "", nil
	}
	port, err := strconv.ParseUint(value, 10, 16)
	if err != nil || port == 0 {
		return "", fmt.Errorf("PORT_PROFILE: %q is not a port", value)
	}
	return net.JoinHostPort("127.0.0.1", strconv.FormatUint(port, 10)), nil
}

func newProfileHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}

// ProfileServerMain serves pprof on address until stop is done. It has a port of its own instead of a route of the
// API: behind a reverse proxy on the same server every request of the API comes from the loopback address, so the
// API can't tell the server itself from the internet.
func (q *Service) ProfileServerMain(stop context.Context, address string) error {
	ctxt := "Router-ProfileServerMain"
	server := &http.Server{
		Addr:    address,
		Handler: newProfileHandler(),
		// a client that sends its request too slowly doesn't hold a connection
		ReadHeaderTimeout: 10 * time.Second,
	}
	defer context.AfterFunc(stop, func() {
		_ = server.Close()
	})()
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		helper.Log(stop, slog.LevelError, err.Error(), ctxt, "ErrListenAndServe")
		return err
	}
	return nil
}
