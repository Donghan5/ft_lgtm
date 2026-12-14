package run

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestRunUploadsTheDirectoryOfASuccessfulRun(t *testing.T) {
	var uploaded []File
	recorder := fakeUploader(func(_ context.Context, files []File) (string, error) {
		uploaded = files
		return testCID, nil
	})
	execution := Execution{Stdout: []byte("out\xff"), Stderr: []byte("err"), Truncated: true}
	pipeline := newSharingPipeline(t, Config{}, Ports{
		Compilers: map[Language]Compiler{"c": compiles(helloModule())},
		Runtime:   executes(execution, nil),
		Uploader:  recorder,
	})
	result, err := pipeline.Run(t.Context(), Request{Language: "c", Source: "int main;"})
	if err != nil || result.Outcome != OutcomeSuccess || result.CID != testCID {
		t.Fatalf("Run() = %+v, %v; want success with CID", result, err)
	}
	want := []File{{"main.c", []byte("int main;")}, {"stdout.txt", []byte("out\xff")}, {"stderr.txt", []byte("err")}}
	if !slices.EqualFunc(uploaded, want, func(a, b File) bool { return a.Name == b.Name && string(a.Data) == string(b.Data) }) {
		t.Fatalf("uploaded %q, want %q", uploaded, want)
	}
}

func TestUploadFailuresAreAPartialSuccess(t *testing.T) {
	waitsForDeadline := fakeUploader(func(ctx context.Context, _ []File) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	})
	lateSuccess := fakeUploader(func(ctx context.Context, _ []File) (string, error) {
		<-ctx.Done()
		return testCID, nil
	})
	tests := map[string]fakeUploader{
		"error":        uploads("", errInjected),
		"timeout":      waitsForDeadline,
		"late success": lateSuccess,
	}
	for name, uploader := range tests {
		t.Run(name, func(t *testing.T) {
			execution := Execution{Stdout: []byte("hi")}
			pipeline := newSharingPipeline(t, Config{UploadTimeout: 20 * time.Millisecond}, Ports{
				Compilers: map[Language]Compiler{"c": compiles(helloModule())},
				Runtime:   executes(execution, nil),
				Uploader:  uploader,
			})
			result, err := pipeline.Run(t.Context(), Request{Language: "c", Source: "x"})
			if err != nil || result.Outcome != OutcomePartialSuccess || result.Warning != WarningIPFSUploadFailed ||
				string(result.Execution.Stdout) != "hi" || result.CID != "" {
				t.Fatalf("Run() = %+v, %v; want partial success keeping the output", result, err)
			}
			requireNoWorkspace(t, pipeline)
			requireSlotFree(t, pipeline)
		})
	}
}

func TestRequestDeadlineDuringUploadIsAnInternalError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancelsRequest := fakeUploader(func(upload context.Context, _ []File) (string, error) {
		cancel()
		<-upload.Done()
		return "", upload.Err()
	})
	pipeline := newSharingPipeline(t, Config{}, Ports{
		Compilers: map[Language]Compiler{"c": compiles(helloModule())},
		Runtime:   executes(Execution{}, nil),
		Uploader:  cancelsRequest,
	})
	if result, err := pipeline.Run(ctx, Request{Language: "c", Source: "x"}); err == nil {
		t.Fatalf("Run() = %+v, nil; want an internal error", result)
	}
	requireNoWorkspace(t, pipeline)
	requireSlotFree(t, pipeline)
}

func TestFailedRunsAreNotUploaded(t *testing.T) {
	never := fakeUploader(func(context.Context, []File) (string, error) {
		t.Error("a failed run was uploaded")
		return "", errors.New("unexpected upload")
	})
	for name, ports := range map[string]Ports{
		"compile error": {
			Compilers: map[Language]Compiler{"c": fakeCompiler(func(context.Context, string, string) ([]byte, error) {
				return nil, &CompileError{Diagnostics: "x"}
			})},
			Runtime: executes(Execution{}, nil),
		},
		"runtime error": {
			Compilers: map[Language]Compiler{"c": compiles(helloModule())},
			Runtime:   executes(Execution{ExitCode: 1}, nil),
		},
	} {
		t.Run(name, func(t *testing.T) {
			ports.Uploader = never
			pipeline := newSharingPipeline(t, Config{}, ports)
			if _, err := pipeline.Run(t.Context(), Request{Language: "c", Source: "x"}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestClassifyKeepsUploadFailuresPartial(t *testing.T) {
	result, err := classify(&UploadError{Err: ErrSourceTooLarge})
	if err != nil || result.Outcome != OutcomePartialSuccess {
		t.Fatalf("classify() = %+v, %v; want partial success", result, err)
	}
}
