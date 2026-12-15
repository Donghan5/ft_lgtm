// Command server is the ft_lgtm backend: POST /api/run compiles C to WebAssembly and runs it in a WASI sandbox.
// The same binary serves as the compiler helper and the per-request wasm child (application.md §4, §5).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"ft_lgtm/backend/internal/compiler"
	"ft_lgtm/backend/internal/httpapi"
	"ft_lgtm/backend/internal/ipfs"
	"ft_lgtm/backend/internal/run"
	"ft_lgtm/backend/internal/wasm"
)

const failedStatus = 1

func main() {
	if len(os.Args) > 1 {
		os.Exit(runSubcommand(os.Args[1:]))
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := serve(logger); err != nil {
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
	server, err := newServer(telemetry)
	if err != nil {
		return err
	}
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	select {
	case err := <-served:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func newServer(telemetry *telemetry) (*http.Server, error) {
	logger := telemetry.logger
	env, err := readEnvironment()
	if err != nil {
		return nil, err
	}
	compilerSettings, err := compilerConfig(env)
	if err != nil {
		return nil, err
	}
	cCompiler, err := compiler.NewC(compilerSettings)
	if err != nil {
		return nil, fmt.Errorf("configure C compiler: %w", err)
	}
	cleanup := telemetry.run.CleanupFailures
	uploader, err := ipfs.NewKubo(env.ipfsRPCURL,
		func(ctx context.Context) { cleanup.Count(ctx, run.CleanupKuboResponse) }, logger)
	if err != nil {
		return nil, err
	}
	ports := run.Ports{
		Compilers: map[run.Language]run.Compiler{"c": cCompiler},
		Runtime:   wasm.NewRuntime(runtimeConfig()),
		Uploader:  uploader,
	}
	pipeline, err := run.New(pipelineConfig(env), ports, telemetry.run, logger)
	if err != nil {
		return nil, err
	}
	handler, err := httpapi.NewHandler(httpConfig(), pipeline, telemetry.http, logger)
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Addr:              env.listenAddress,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}, nil
}
