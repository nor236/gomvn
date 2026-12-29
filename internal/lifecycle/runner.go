package lifecycle

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/nor236/gomvn/internal/buildlog"
	"github.com/nor236/gomvn/internal/config"
)

// TargetResult is the stable result model shared by build/package/release stages.
type TargetResult struct {
	Target   config.Target `json:"target"`
	Status   string        `json:"status"`
	Output   string        `json:"output,omitempty"`
	Duration time.Duration `json:"duration"`
	Error    string        `json:"error,omitempty"`
}

type TargetFunc func(context.Context, config.Target) (string, error)

// RunTargets executes independent targets with bounded concurrency. Results are
// returned in the same order as targets, regardless of completion order.
func RunTargets(ctx context.Context, targets []config.Target, parallel int, fn TargetFunc) ([]TargetResult, error) {
	if parallel < 1 {
		parallel = 1
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("no build targets configured")
	}
	if fn == nil {
		return nil, fmt.Errorf("target function is nil")
	}

	results := make([]TargetResult, len(targets))
	jobs := make(chan int)
	var wg sync.WaitGroup
	workers := parallel
	if workers > len(targets) {
		workers = len(targets)
	}
	buildlog.Info(buildlog.Stage, "building targets",
		buildlog.F("targets", len(targets)),
		buildlog.F("parallel", workers))
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				target := targets[i]
				start := time.Now()
				output, err := fn(ctx, target)
				result := TargetResult{Target: target, Output: output, Duration: time.Since(start)}
				if err != nil {
					result.Status = "failed"
					result.Error = err.Error()
					buildlog.Error(buildlog.Detail, "target failed",
						buildlog.F("target", target.String()),
						buildlog.F("duration", result.Duration),
						buildlog.F("error", err))
				} else {
					result.Status = "success"
					buildlog.Info(buildlog.Detail, "target built",
						buildlog.F("target", target.String()),
						buildlog.F("duration", result.Duration),
						buildlog.F("output", output))
				}
				results[i] = result
			}
		}()
	}

sendLoop:
	for i := range targets {
		select {
		case <-ctx.Done():
			break sendLoop
		case jobs <- i:
		}
	}
	close(jobs)
	wg.Wait()

	var failures []string
	for i, r := range results {
		if r.Status == "failed" {
			failures = append(failures, fmt.Sprintf("%s: %s", r.Target.String(), r.Error))
		}
		if r.Status == "" {
			results[i] = TargetResult{Target: targets[i], Status: "cancelled", Error: ctx.Err().Error()}
		}
	}
	if ctx.Err() != nil {
		failures = append(failures, ctx.Err().Error())
	}
	if len(failures) > 0 {
		sort.Strings(failures)
		buildlog.Error(buildlog.Stage, "targets finished",
			buildlog.F("status", "failed"),
			buildlog.F("failures", len(failures)))
		return results, fmt.Errorf("build failed: %v", failures)
	}
	buildlog.Info(buildlog.Stage, "targets finished",
		buildlog.F("status", "success"),
		buildlog.F("targets", len(targets)))
	return results, nil
}
