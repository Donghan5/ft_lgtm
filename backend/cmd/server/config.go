package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"

	"ft_lgtm/backend/internal/compiler"
	"ft_lgtm/backend/internal/httpapi"
	"ft_lgtm/backend/internal/run"
	"ft_lgtm/backend/internal/wasm"
)

// Single source of the limits and timeouts (rules/clean-code.md J1; application.md §3.3, §4, §5, §6, §6.1).
const (
	kibibyte = 1 << 10
	mebibyte = 1 << 20
	gibibyte = 1 << 30

	sourceLimit      = 64 * kibibyte
	bodyLimit        = 512 * kibibyte
	executionSlots   = 4
	admissionWait    = 0
	compileTimeout   = 15 * time.Second
	initTimeout      = 5 * time.Second
	executionTimeout = 5 * time.Second
	uploadTimeout    = 5 * time.Second
	requestTimeout   = 35 * time.Second
	ipfsGatewayURL   = "http://ipfs.lgtm.local"
	applicationURL   = "http://lgtm.local"

	shortURLTimeout     = time.Second
	shortIDRetries      = 3
	shortURLBusyTimeout = 250 * time.Millisecond

	// Availability verification (application.md §6.1, §8.2; docs/milestones.md §5.4 DEC-06). One provider query is
	// bounded by discoveryAttempt and followed by discoveryPause.
	verificationTimeout = 180 * time.Second
	verificationLimit   = 4
	discoveryAttempt    = 20 * time.Second
	discoveryPause      = 2 * time.Second

	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 40 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = requestTimeout
	// With shutdownTimeout and shutdownFlush it stays below terminationGracePeriodSeconds of k8s/app/backend.yaml.
	cancelledRequestTimeout = 3 * time.Second

	guestMemoryBytes = 10 * mebibyte
	guestOutputBytes = 10 * kibibyte
	epochTick        = 10 * time.Millisecond
	childDataBytes   = 256 * mebibyte
	childGrace       = time.Second
	profileBytes     = 8 * mebibyte

	compilerCPUSeconds = 15
	compilerDataBytes  = 1 * gibibyte
	compilerFileBytes  = 16 * mebibyte
	compilerOpenFiles  = 64
	compilerProcesses  = 128
	diagnosticsLimit   = 64 * kibibyte
	compilerWaitDelay  = time.Second
)

// environment names the settings that depend on the deployment rather than on the specification.
type environment struct {
	listenAddress     string
	workspaceRoot     string
	toolchainDir      string
	linkCommandFile   string
	rustDir           string
	goDir             string
	assemblyScriptDir string
	ipfsRPCURL        string
	verificationURL   string
	shortURLDatabase  string
	systemLibraryDirs []string
	profiling         bool
}

func readProfiling() (bool, error) {
	switch setting := os.Getenv("LGTM_PROFILING"); setting {
	case "", "on":
		return true, nil
	case "off":
		return false, nil
	default:
		return false, fmt.Errorf("LGTM_PROFILING must be on or off, not %q", setting)
	}
}

func readEnvironment() (environment, error) {
	profiling, err := readProfiling()
	if err != nil {
		return environment{}, err
	}
	env := environment{
		listenAddress:     os.Getenv("LGTM_LISTEN_ADDRESS"),
		workspaceRoot:     os.Getenv("LGTM_WORKSPACE_ROOT"),
		toolchainDir:      os.Getenv("LGTM_TOOLCHAIN_DIR"),
		linkCommandFile:   os.Getenv("LGTM_LINK_COMMAND_FILE"),
		rustDir:           os.Getenv("LGTM_RUST_DIR"),
		goDir:             os.Getenv("LGTM_GO_DIR"),
		assemblyScriptDir: os.Getenv("LGTM_ASSEMBLYSCRIPT_DIR"),
		ipfsRPCURL:        os.Getenv("LGTM_IPFS_RPC_URL"),
		verificationURL:   os.Getenv("LGTM_VERIFICATION_PEER_RPC_URL"),
		shortURLDatabase:  os.Getenv("LGTM_SHORT_URL_DATABASE"),
		systemLibraryDirs: []string{"/usr/lib", "/usr/lib64"},
		profiling:         profiling,
	}
	if slices.Contains([]string{env.listenAddress, env.workspaceRoot, env.toolchainDir, env.linkCommandFile, env.rustDir,
		env.goDir, env.assemblyScriptDir, env.ipfsRPCURL, env.verificationURL, env.shortURLDatabase}, "") {
		return environment{}, errors.New("LGTM_LISTEN_ADDRESS, LGTM_WORKSPACE_ROOT, LGTM_TOOLCHAIN_DIR, " +
			"LGTM_LINK_COMMAND_FILE, LGTM_RUST_DIR, LGTM_GO_DIR, LGTM_ASSEMBLYSCRIPT_DIR, LGTM_IPFS_RPC_URL, " +
			"LGTM_VERIFICATION_PEER_RPC_URL and LGTM_SHORT_URL_DATABASE must be set")
	}
	return env, nil
}

func pipelineConfig(env environment) run.Config {
	return run.Config{
		SourceLimit:     sourceLimit,
		Slots:           executionSlots,
		AdmissionWait:   admissionWait,
		UploadTimeout:   uploadTimeout,
		ShortURLTimeout: shortURLTimeout,
		ShortIDRetries:  shortIDRetries,
		WorkspaceRoot:   env.workspaceRoot,

		VerificationTimeout: verificationTimeout,
		VerificationLimit:   verificationLimit,
	}
}

func compilerConfig(env environment, toolchainDir string) compiler.Config {
	return compiler.Config{
		ToolchainDir:      toolchainDir,
		SystemLibraryDirs: env.systemLibraryDirs,
		Timeout:           compileTimeout,
		Limits: compiler.ProcessLimits{
			CPUSeconds: compilerCPUSeconds,
			DataBytes:  compilerDataBytes,
			FileBytes:  compilerFileBytes,
			OpenFiles:  compilerOpenFiles,
			Processes:  compilerProcesses,
		},
		OutputLimit: diagnosticsLimit,
		WaitDelay:   compilerWaitDelay,
		Profiling:   env.profiling,
	}
}

func newCompilers(env environment, onCleanupFailure func(context.Context),
	logger *slog.Logger) (map[run.Language]run.Compiler, error) {
	linkCommand, err := os.ReadFile(env.linkCommandFile)
	if err != nil {
		return nil, fmt.Errorf("read link command: %w", err)
	}
	config := func(toolchainDir string) compiler.Config {
		config := compilerConfig(env, toolchainDir)
		config.OnCleanupFailure, config.Logger = onCleanupFailure, logger
		return config
	}
	c, cErr := compiler.NewC(config(env.toolchainDir), string(linkCommand))
	rust, rustErr := compiler.NewRust(config(env.rustDir))
	golang, goErr := compiler.NewGo(config(env.goDir))
	assemblyScript, assemblyScriptErr := compiler.NewAssemblyScript(config(env.assemblyScriptDir))
	if err := errors.Join(cErr, rustErr, goErr, assemblyScriptErr); err != nil {
		return nil, fmt.Errorf("configure compilers: %w", err)
	}
	return map[run.Language]run.Compiler{"c": c, "rust": rust, "go": golang, "assemblyscript": assemblyScript}, nil
}

func runtimeConfig(env environment) wasm.Config {
	config := wasm.Config{
		Limits: wasm.Limits{
			MemoryBytes: guestMemoryBytes,
			OutputBytes: guestOutputBytes,
			Execution:   executionTimeout,
			EpochTick:   epochTick,
		},
		ChildDataBytes: childDataBytes,
		Initialization: initTimeout,
		Grace:          childGrace,
	}
	if env.profiling {
		config.ProfileBytes = profileBytes
	}
	return config
}

func httpConfig() httpapi.Config {
	return httpapi.Config{BodyLimit: bodyLimit, RequestTimeout: requestTimeout, GatewayURL: ipfsGatewayURL,
		ApplicationURL: applicationURL}
}
