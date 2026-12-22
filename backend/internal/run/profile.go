package run

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
)

// Attributes of the execution span (observability.md §7).
const (
	attributeProfileStatus       = "profile.status"
	attributeProfileCPUTime      = "profile.cpu_time_us"
	attributeProfileSamples      = "profile.samples"
	attributeProfileHotFunctions = "profile.hot_functions"
	attributeProfileMemoryStart  = "profile.memory.initial_bytes"
	attributeProfileMemoryPeak   = "profile.memory.peak_bytes"
	attributeProfileMemoryGrown  = "profile.memory.grown_bytes"
	attributeProfileAllocations  = "profile.allocations.count"
	attributeProfileRequested    = "profile.allocations.requested_bytes"

	profileComplete    = "complete"
	profileTruncated   = "truncated"
	profileUnavailable = "unavailable"

	percent = 100
)

// Profile describes the resource use of one guest run (application.md §10). Err reports a lost profile; the other fields
// are then zero.
type Profile struct {
	Err                error
	Truncated          bool
	CPUTime            time.Duration
	Samples            int
	HotFunctions       []HotFunction
	InitialMemoryBytes int64
	PeakMemoryBytes    int64
	// Allocations is nil for a language without allocation counters. The guest can forge them.
	Allocations *Allocations
}

// HotFunction is a guest function with the share of samples, from 0 to 1, in which it ran itself.
type HotFunction struct {
	Name  string
	Share float64
}

// Allocations counts the requests to the guest language's allocator, freed ones included.
type Allocations struct {
	Count          int64
	RequestedBytes int64
}

func (p *Profile) attributes() []attribute.KeyValue {
	if p.Err != nil {
		return []attribute.KeyValue{attribute.String(attributeProfileStatus, profileUnavailable)}
	}
	status := profileComplete
	if p.Truncated {
		status = profileTruncated
	}
	attributes := []attribute.KeyValue{
		attribute.String(attributeProfileStatus, status),
		attribute.Int64(attributeProfileCPUTime, p.CPUTime.Microseconds()),
		attribute.Int(attributeProfileSamples, p.Samples),
		attribute.Int64(attributeProfileMemoryStart, p.InitialMemoryBytes),
		attribute.Int64(attributeProfileMemoryPeak, p.PeakMemoryBytes),
		attribute.Int64(attributeProfileMemoryGrown, p.PeakMemoryBytes-p.InitialMemoryBytes),
	}
	if len(p.HotFunctions) > 0 {
		functions := make([]string, len(p.HotFunctions))
		for i, function := range p.HotFunctions {
			functions[i] = fmt.Sprintf("%s %.0f%%", function.Name, math.Round(function.Share*percent))
		}
		attributes = append(attributes, attribute.String(attributeProfileHotFunctions, strings.Join(functions, ", ")))
	}
	if p.Allocations != nil {
		attributes = append(attributes, attribute.Int64(attributeProfileAllocations, p.Allocations.Count),
			attribute.Int64(attributeProfileRequested, p.Allocations.RequestedBytes))
	}
	return attributes
}

// recordProfile puts the profile, nil when there is none, on the execution span. A lost profile is logged and changes
// neither the outcome nor the span status (application.md §10). The record has no event: it is not that of a stage.
func (p *Pipeline) recordProfile(ctx context.Context, stage stage, profile *Profile) {
	if profile == nil {
		return
	}
	stage.span.SetAttributes(profile.attributes()...)
	if profile.Err != nil {
		p.logger.WarnContext(ctx, "profile unavailable", slog.String("error", profile.Err.Error()))
	}
}
