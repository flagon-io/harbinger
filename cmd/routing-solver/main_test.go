package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func settings(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestLoadFailsClosed(t *testing.T) {
	t.Parallel()
	for name, vars := range map[string]map[string]string{
		"no port":       {"VROOM_PATH": "/usr/local/bin/vroom"},
		"no vroom":      {"PORT": "3000"},
		"bad explore":   {"PORT": "3000", "VROOM_PATH": "vroom", "VROOM_EXPLORE": "9"},
		"bad threads":   {"PORT": "3000", "VROOM_PATH": "vroom", "VROOM_THREADS": "many"},
		"no solves":     {"PORT": "3000", "VROOM_PATH": "vroom", "VROOM_SOLVES": "0"},
		"bad solves 2x": {"PORT": "3000", "VROOM_PATH": "vroom", "VROOM_SOLVES": "-1"},
	} {
		if _, _, err := load(settings(vars)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	s, port, err := load(settings(map[string]string{"PORT": "3000", "VROOM_PATH": "vroom", "VROOM_THREADS": "4"}))
	if err != nil || port != "3000" || !slices.Equal(s.args[:4], []string{"-t", "4", "-x", "5"}) || cap(s.slots) != 2 {
		t.Errorf("%+v %q %v", s, port, err)
	}
}

func solverAnswering(out string, err error) *solver {
	return &solver{slots: make(chan struct{}, 1), run: func(context.Context, []string, []byte) ([]byte, error) {
		return []byte(out), err
	}}
}

func post(t *testing.T, s *solver, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body)))
	return w
}

func TestSolveAnswersAsVROOMDoes(t *testing.T) {
	t.Parallel()
	exit := errors.New("exit status 1")
	for name, tc := range map[string]struct {
		out    string
		err    error
		body   string
		status int
	}{
		"a solution":          {out: `{"code":0,"routes":[]}`, body: `{"jobs":[]}`, status: 200},
		"the problem's fault": {out: `{"code":2,"error":"Invalid profile: bus."}`, err: exit, body: `{}`, status: 400},
		"its own fault":       {out: `{"code":1,"error":"Internal error"}`, err: exit, body: `{}`, status: 500},
		"no answer at all":    {out: ``, err: exit, body: `{}`, status: 500},
		"not JSON":            {out: `{"code":0}`, body: `{"jobs":`, status: 400},
	} {
		w := post(t, solverAnswering(tc.out, tc.err), tc.body)
		if w.Code != tc.status {
			t.Errorf("%s: %d, want %d: %s", name, w.Code, tc.status, w.Body)
		}
		if tc.out != "" && tc.body != `{"jobs":` && w.Body.String() != tc.out {
			t.Errorf("%s: body %s, want vroom's own %s", name, w.Body, tc.out)
		}
	}
}

func TestSolveRefusesWhenBusy(t *testing.T) {
	t.Parallel()
	s := solverAnswering(`{"code":0}`, nil)
	s.slots <- struct{}{}
	if w := post(t, s, `{}`); w.Code != http.StatusServiceUnavailable {
		t.Errorf("busy: %d, want 503", w.Code)
	}
}

func TestHealth(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	solverAnswering("", nil).handler().ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil))
	if w.Code != http.StatusOK {
		t.Errorf("health: %d", w.Code)
	}
}
