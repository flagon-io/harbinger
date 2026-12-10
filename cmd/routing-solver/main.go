// Command routing-solver is the routing engine's solver, as a service: VROOM, the vehicle-routing solver, behind a
// small HTTP front (docs/engineering/routing.md). POST / takes a VROOM problem, with its matrix, and answers VROOM's
// solution; GET /health answers 200. Each solve runs the vroom binary once, the problem on its standard input; a few
// run at once, and past that a request is refused, 503, so a burst never takes the Machine's memory.
//
// It reads PORT (required), VROOM_PATH (required: the vroom binary), and optionally VROOM_THREADS, VROOM_EXPLORE (0 to
// 5) and VROOM_SOLVES (how many at once). It logs JSON on stdout, never a problem or a solution: they hold places.
package main

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

// maxProblem is the largest problem taken: a matrix of a few hundred places is a few MB of JSON.
const maxProblem = 32 << 20

// solveTimeout bounds one solve, under the API's own wait for it.
const solveTimeout = 50 * time.Second

func main() {
	if err := run(os.Getenv); err != nil {
		slog.Error("routing-solver stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(getenv func(string) string) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("version", getenv("VERSION")))
	s, port, err := load(getenv)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: ":" + port, Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: solveTimeout + 10*time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	slog.Info("routing-solver listening", "port", port)
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

// solver runs vroom.
type solver struct {
	args  []string
	slots chan struct{}
	// run runs vroom with args, problem on its standard input, and gives its standard output.
	run func(ctx context.Context, args []string, problem []byte) ([]byte, error)
}

// load reads the settings, failing closed on a missing or malformed one.
func load(getenv func(string) string) (*solver, string, error) {
	port := getenv("PORT")
	if port == "" {
		return nil, "", errors.New("PORT is not set: the port to listen on, such as 3000")
	}
	path := getenv("VROOM_PATH")
	if path == "" {
		return nil, "", errors.New("VROOM_PATH is not set: the vroom binary, such as /usr/local/bin/vroom")
	}
	number := func(name string, fallback, low, high int) (int, error) {
		v := getenv(name)
		if v == "" {
			return fallback, nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < low || n > high {
			return 0, fmt.Errorf("%s is not a whole number from %d to %d", name, low, high)
		}
		return n, nil
	}
	threads, err := number("VROOM_THREADS", 2, 1, 64)
	if err != nil {
		return nil, "", err
	}
	explore, err := number("VROOM_EXPLORE", 5, 0, 5)
	if err != nil {
		return nil, "", err
	}
	solves, err := number("VROOM_SOLVES", 2, 1, 64)
	if err != nil {
		return nil, "", err
	}
	s := &solver{
		args:  []string{"-t", strconv.Itoa(threads), "-x", strconv.Itoa(explore), "-l", strconv.Itoa(int(solveTimeout.Seconds()) - 5)},
		slots: make(chan struct{}, solves),
		run: func(ctx context.Context, args []string, problem []byte) ([]byte, error) {
			cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // the image's own vroom, and our own flags
			cmd.Stdin = bytes.NewReader(problem)
			return cmd.Output()
		},
	}
	return s, port, nil
}

func (s *solver) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /{$}", s.solve)
	return mux
}

// answer is VROOM's own error shape: {"code": n, "error": "..."}.
func answer(w http.ResponseWriter, status, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, map[string]any{"code": code, "error": message})
}

func (s *solver) solve(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	problem, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxProblem))
	if err != nil {
		answer(w, http.StatusRequestEntityTooLarge, 2, "the problem is too large")
		return
	}
	if !jsontext.Value(problem).IsValid() {
		answer(w, http.StatusBadRequest, 2, "the problem isn't JSON")
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		answer(w, http.StatusServiceUnavailable, 1, "busy: every solve is taken, try again shortly")
		slog.WarnContext(r.Context(), "solve refused, busy")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), solveTimeout)
	defer cancel()
	out, err := s.run(ctx, s.args, problem)
	// vroom writes its solution, or its error as {"code": n, "error": ...}, on its standard output, and exits 0 only on
	// a solution: its code says whose fault a failure was, 2 the problem's, 1 or 3 its own or its router's.
	var result struct {
		Code  int    `json:"code"`
		Error string `json:"error"`
	}
	if len(out) == 0 || json.Unmarshal(out, &result) != nil {
		slog.ErrorContext(r.Context(), "vroom failed", "error", fmt.Sprint(err), "ms", time.Since(start).Milliseconds())
		answer(w, http.StatusInternalServerError, 1, "the solver failed")
		return
	}
	status := http.StatusOK
	switch {
	case result.Code == 2:
		status = http.StatusBadRequest
	case result.Code != 0:
		status = http.StatusInternalServerError
	}
	slog.InfoContext(r.Context(), "solved", "code", result.Code, "status", status, "ms", time.Since(start).Milliseconds(),
		"bytes", len(problem))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(out)
}
