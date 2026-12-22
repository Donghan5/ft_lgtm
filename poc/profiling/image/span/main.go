// Command span runs guests with the profiler and sends one execution span per run, with the profile.* attributes of
// observability.md §7, to the Collector named by OTEL_EXPORTER_OTLP_ENDPOINT. PF3 of MS13; run it from the backend module.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	ctx := context.Background()
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithInsecure())
	check(err)
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "backend"))))
	for _, module := range os.Args[2:] {
		_, span := provider.Tracer("poc").Start(ctx, "execution")
		output, err := exec.Command(os.Args[1], "-profile", "-raw=/tmp/raw", module).Output()
		check(err)
		var run struct {
			CPUMicros                                              int64
			Samples                                                int
			InitialMemory, PeakMemory, Allocations, AllocatedBytes int64
			SamplingStopped, Counted                               bool
		}
		check(json.Unmarshal(output, &run))
		parsed, err := exec.Command(os.Args[1], "-parse", "/tmp/raw").Output()
		check(err)
		var hot []struct {
			Name string
			Self int
		}
		check(json.Unmarshal(parsed, &hot))
		var functions []string
		for _, f := range hot {
			if f.Self > 0 {
				functions = append(functions, fmt.Sprintf("%s %.0f%%", f.Name[:min(len(f.Name), 64)], 100*float64(f.Self)/float64(run.Samples)))
			}
		}
		status := "complete"
		if run.SamplingStopped {
			status = "truncated"
		}
		span.SetAttributes(attribute.String("profile.status", status), attribute.Float64("profile.cpu_time_ms", float64(run.CPUMicros)/1000),
			attribute.Int("profile.samples", run.Samples), attribute.Int64("profile.memory.initial_bytes", run.InitialMemory),
			attribute.Int64("profile.memory.peak_bytes", run.PeakMemory), attribute.Int64("profile.memory.grown_bytes", run.PeakMemory-run.InitialMemory))
		if len(functions) > 0 {
			span.SetAttributes(attribute.StringSlice("profile.hot_functions", functions))
		}
		if run.Counted {
			span.SetAttributes(attribute.Int64("profile.allocations.count", run.Allocations), attribute.Int64("profile.allocations.requested_bytes", run.AllocatedBytes))
		}
		fmt.Println(span.SpanContext().TraceID(), module, string(output))
		span.End()
	}
	check(provider.Shutdown(ctx))
}
