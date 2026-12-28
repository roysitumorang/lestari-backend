package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProfileAddress(t *testing.T) {
	t.Setenv("PORT_PROFILE", "")
	if got, err := ProfileAddress(); err != nil || got != "" {
		t.Fatalf("off: %q %v", got, err)
	}
	t.Setenv("PORT_PROFILE", "6060")
	if got, err := ProfileAddress(); err != nil || got != "127.0.0.1:6060" {
		t.Fatalf("6060: %q %v", got, err)
	}
	for _, value := range []string{"0", "-1", "65536", "0.0.0.0:6060", "soon"} {
		t.Setenv("PORT_PROFILE", value)
		if _, err := ProfileAddress(); err == nil {
			t.Errorf("%q: no error", value)
		}
	}
}

func TestProfileHandler(t *testing.T) {
	handler := newProfileHandler()
	for path, want := range map[string]int{
		"/debug/pprof/":        http.StatusOK,
		"/debug/pprof/heap":    http.StatusOK,
		"/debug/pprof/cmdline": http.StatusOK,
		"/env":                 http.StatusNotFound,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if recorder.Code != want {
			t.Errorf("%s: %d, want %d", path, recorder.Code, want)
		}
	}
}
