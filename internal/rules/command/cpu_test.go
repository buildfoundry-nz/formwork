package command_test

import (
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/buildfoundry-nz/formwork/internal/rules"
)

func directChildCPU(t *testing.T, script string) time.Duration {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("direct child failed: %v: %s", err, out)
	}
	return cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
}

func commandChildCPU(t *testing.T, script string) time.Duration {
	t.Helper()
	c := build(t, "cmd: [sh, -c, "+strconv.Quote(script)+"]\n")
	if matches, err := finalize(t, c); err != nil || len(matches) != 0 {
		t.Fatalf("command failed: matches=%v err=%v", matches, err)
	}
	return rules.OffThreadCPUOf(c)
}

func busyLoop(n int) string {
	return fmt.Sprintf("i=0; while [ $i -lt %d ]; do i=$((i+1)); done", n)
}

func calibrateBusyLoop(t *testing.T) (int, time.Duration) {
	t.Helper()
	for n := 10_000; n <= 2_560_000; n *= 2 {
		cpu := directChildCPU(t, busyLoop(n))
		if cpu >= 300*time.Millisecond {
			return n, cpu
		}
	}
	t.Fatal("could not calibrate a shell busy loop to 300ms of CPU")
	return 0, 0
}

// pairedCPURatio interleaves direct and metered executions and returns the
// median per-pair ratio. Taking medians separately can pair a slow direct window
// with a fast metered one even when each charge is complete.
func pairedCPURatio(t *testing.T, script string) (float64, []float64) {
	t.Helper()
	const samples = 5
	ratios := make([]float64, samples)
	for i := 0; i < samples; i++ {
		direct := directChildCPU(t, script)
		got := commandChildCPU(t, script)
		ratios[i] = float64(got) / float64(direct)
	}
	sort.Float64s(ratios)
	return ratios[len(ratios)/2], ratios
}

func TestCommandSleepCPUIsNotWall(t *testing.T) {
	start := time.Now()
	cpu := commandChildCPU(t, "sleep 1")
	wall := time.Since(start)
	if wall < 900*time.Millisecond {
		t.Fatalf("sleep wall = %s, want about one second", wall)
	}
	if cpu >= 200*time.Millisecond {
		t.Fatalf("sleep child CPU = %s, want under 200ms (wall %s)", cpu, wall)
	}
}

func TestCommandBusyLoopCPUTracksDirectChild(t *testing.T) {
	n, _ := calibrateBusyLoop(t)
	ratio, ratios := pairedCPURatio(t, busyLoop(n))
	if ratio < 0.8 {
		t.Fatalf("median command/direct CPU ratio = %.3f, want at least 80%%; paired ratios = %v", ratio, ratios)
	}
}

func TestCommandWaitedGrandchildCPUIsCharged(t *testing.T) {
	n, _ := calibrateBusyLoop(t)
	outer := "sh -c '" + busyLoop(n) + "'"
	ratio, ratios := pairedCPURatio(t, outer)
	if ratio < 0.8 {
		t.Fatalf("median waited-grandchild/direct CPU ratio = %.3f, want at least 80%%; paired ratios = %v", ratio, ratios)
	}
}
