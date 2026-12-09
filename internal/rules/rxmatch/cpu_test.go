package rxmatch

import (
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/buildfoundry-nz/formwork/internal/cputime"
)

func TestCompileRequiresAMeter(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Compile accepted a nil meter")
		}
	}()
	_, _ = Compile("test", "a", "re2", nil)
}

func TestRegexp2ChargesTheCallingRule(t *testing.T) {
	var meter cputime.Meter
	compiled, err := Compile("test", "(a+)+$", "regexp2", &meter)
	if err != nil {
		t.Fatal(err)
	}
	matcher := compiled.(pcreMatcher)
	var input string
	var direct time.Duration
	calibrated := false
	for n := 8; n <= 26; n++ {
		input = strings.Repeat("a", n) + "!"
		direct = regexp2ThreadCPU(t, matcher, input)
		if direct >= 100*time.Millisecond {
			calibrated = true
			break
		}
	}
	if !calibrated {
		t.Fatal("could not calibrate a regexp2 match to at least 100ms")
	}
	if direct > 700*time.Millisecond {
		t.Skipf("calibration jumped to %s, too near the match timeout for a stable comparison", direct)
	}

	ratios := make([]float64, 0, 5)
	for range 5 {
		direct = regexp2ThreadCPU(t, matcher, input)
		before := meter.OffThreadCPU()
		if _, err := matcher.MatchString(input); err != nil {
			t.Fatal(err)
		}
		metered := meter.OffThreadCPU() - before
		ratios = append(ratios, float64(metered)/float64(direct))
	}
	sort.Float64s(ratios)
	median := ratios[len(ratios)/2]
	if median < 0.7 || median > 1.3 {
		t.Fatalf("median metered/direct regexp2 CPU ratio = %.3f, want within 30%%; paired ratios = %v", median, ratios)
	}
}

func regexp2ThreadCPU(t *testing.T, matcher pcreMatcher, input string) time.Duration {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before, beforeOK := cputime.Thread()
	_, err := matcher.re.MatchString(input)
	after, afterOK := cputime.Thread()
	if !beforeOK || !afterOK {
		t.Skip("thread CPU clock is unsupported")
	}
	if err != nil {
		t.Fatalf("direct regexp2 match failed: %v", err)
	}
	return after - before
}
