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

func serve(logger *slog.Logger) error {
	server, err := newServer(logger)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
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

func newServer(logger *slog.Logger) (*http.Server, error) {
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
	uploader, err := ipfs.NewKubo(env.ipfsRPCURL, logger)
	if err != nil {
		return nil, err
	}
	ports := run.Ports{
		Compilers: map[run.Language]run.Compiler{"c": cCompiler},
		Runtime:   wasm.NewRuntime(runtimeConfig()),
		Uploader:  uploader,
	}
	pipeline, err := run.New(pipelineConfig(env), ports, logger)
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Addr:              env.listenAddress,
		Handler:           httpapi.NewHandler(httpConfig(), pipeline, logger),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}, nil
}
