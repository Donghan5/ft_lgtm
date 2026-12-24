// Command server is the ft_lgtm backend: POST /api/run compiles a program to WebAssembly and runs it in a WASI sandbox,
// and GET /s/<short_id> redirects to the directory of a run on IPFS.
// The same binary serves as the compiler helper and the per-request wasm child (application.md §4, §5).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ft_lgtm/backend/internal/compiler"
	"ft_lgtm/backend/internal/httpapi"
	"ft_lgtm/backend/internal/ipfs"
	"ft_lgtm/backend/internal/run"
	"ft_lgtm/backend/internal/shorturl"
	"ft_lgtm/backend/internal/verify"
	"ft_lgtm/backend/internal/wasm"
)

const (
	failedStatus     = 1
	threadStackBytes = 8 << 20
)

func main() {
	if len(os.Args) > 1 {
		os.Exit(runSubcommand(os.Args[1:]))
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	err := boundThreadStacks()
	if err == nil {
		err = serve(logger)
	}
	if err != nil {
		logger.Error("server stopped", slog.String("error", err.Error()))
		os.Exit(failedStatus)
	}
}

// runSubcommand runs the compiler helper or the wasm child. Neither returns on success: the helper execs the compiler
// and the child exits after its report.
func runSubcommand(args []string) int {
	switch {
	case args[0] == compiler.HelperCommand && len(args) == 1:
		fmt.Fprintln(os.Stderr, "compile helper:", compiler.RunHelper(os.Stdin))
		return compiler.HelperFailedStatus
	case args[0] == wasm.ChildCommand && len(args) == 1:
		if err := wasm.RunChild(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "wasm child:", err)
			return failedStatus
		}
		return 0
	}
	fmt.Fprintln(os.Stderr, "unknown subcommand")
	return failedStatus
}

// boundThreadStacks lowers the default thread stack size that the child processes inherit. In the wasm child, thread stacks
// count against its memory limit (application.md §5).
func boundThreadStacks() error {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_STACK, &limit); err != nil {
		return fmt.Errorf("read stack limit: %w", err)
	}
	if limit.Cur <= threadStackBytes {
		return nil
	}
	limit.Cur = threadStackBytes
	if err := syscall.Setrlimit(syscall.RLIMIT_STACK, &limit); err != nil {
		return fmt.Errorf("lower stack limit: %w", err)
	}
	return nil
}

func serve(logger *slog.Logger) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	telemetry, err := startTelemetry(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if flushErr := flush(ctx, telemetry.shutdown, telemetry.abortExports); flushErr != nil {
			logger.Warn("telemetry not flushed", slog.String("error", flushErr.Error()))
		}
	}()
	env, err := readEnvironment()
	if err != nil {
		return err
	}
	shortURLs := openShortURLs(ctx, env, telemetry)
	defer func() {
		if closeErr := shortURLs.Close(); closeErr != nil {
			closing := context.WithoutCancel(ctx)
			telemetry.logger.WarnContext(closing, "short URL store not closed", slog.String("error", closeErr.Error()))
			telemetry.run.CleanupFailures.Count(closing, run.CleanupShortURLStore)
		}
	}()
	server, pipeline, err := newServer(env, shortURLs, telemetry)
	if err != nil {
		return err
	}
	// After listen, which ends every request: no verification starts once Close has begun.
	defer pipeline.Close()
	return listen(ctx, server, shutdownTimeout)
}

// openShortURLs never fails: without the store only short URLs are unavailable, and the store opens its file again on
// the next use (application.md §9.2).
func openShortURLs(ctx context.Context, env environment, telemetry *telemetry) *shorturl.Store {
	logger, cleanup := telemetry.logger, telemetry.run.CleanupFailures
	store := shorturl.New(env.shortURLDatabase, shortURLBusyTimeout,
		func(ctx context.Context) { cleanup.Count(ctx, run.CleanupShortURLStore) }, logger)
	ctx, cancel := context.WithTimeout(ctx, shortURLTimeout)
	defer cancel()
	if err := store.Open(ctx); err != nil {
		logger.WarnContext(ctx, "short URLs unavailable", slog.String("error", err.Error()))
	}
	return store
}

// listen serves until ctx ends and gives the requests in progress the time finish. It cancels those still running and
// waits for them too, because its caller closes what they use.
func listen(ctx context.Context, server *http.Server, finish time.Duration) error {
	requests, cancelRequests := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelRequests()
	server.BaseContext = func(net.Listener) context.Context { return requests }
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	select {
	case err := <-served:
		cancelRequests()
		return errors.Join(fmt.Errorf("listen: %w", err), awaitRequests(ctx, server, cancelledRequestTimeout))
	case <-ctx.Done():
	}
	if err := awaitRequests(ctx, server, finish); err != nil {
		cancelRequests()
		return errors.Join(err, awaitRequests(ctx, server, cancelledRequestTimeout))
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func awaitRequests(ctx context.Context, server *http.Server, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func newServer(env environment, shortURLs run.ShortURLStore, telemetry *telemetry) (*http.Server, *run.Pipeline,
	error) {
	logger, cleanup := telemetry.logger, telemetry.run.CleanupFailures
	compilers, err := newCompilers(env,
		func(ctx context.Context) { cleanup.Count(ctx, run.CleanupWorkspace) }, logger)
	if err != nil {
		return nil, nil, err
	}
	uploader, err := ipfs.NewKubo(env.ipfsRPCURL,
		func(ctx context.Context) { cleanup.Count(ctx, run.CleanupKuboResponse) }, logger)
	if err != nil {
		return nil, nil, err
	}
	verifier, err := verify.New(verify.Config{RPCURL: env.verificationURL, Attempt: discoveryAttempt,
		Pause: discoveryPause}, uploader.PeerID,
		func(ctx context.Context) { cleanup.Count(ctx, run.CleanupVerificationResponse) }, logger)
	if err != nil {
		return nil, nil, err
	}
	runtime := runtimeConfig(env)
	runtime.OnCleanupFailure = func(ctx context.Context) { cleanup.Count(ctx, run.CleanupProfilePipe) }
	runtime.Logger = logger
	ports := run.Ports{
		Compilers: compilers,
		Runtime:   wasm.NewRuntime(runtime),
		Uploader:  uploader,
		ShortURLs: shortURLs,
		Verifier:  verifier,
	}
	pipeline, err := run.New(pipelineConfig(env), ports, telemetry.run, logger)
	if err != nil {
		return nil, nil, err
	}
	handler, err := httpapi.NewHandler(httpConfig(), pipeline, telemetry.http, logger)
	if err != nil {
		pipeline.Close()
		return nil, nil, err
	}
	return &http.Server{
		Addr:              env.listenAddress,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}, pipeline, nil
}
