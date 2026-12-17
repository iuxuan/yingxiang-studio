package generation

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
)

func tinyJPEG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 12)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseMaxLiveCalls(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{"", DefaultMaxLiveCallsPerBoot},
		{"   ", DefaultMaxLiveCallsPerBoot},
		{"abc", DefaultMaxLiveCallsPerBoot},
		{"0", DefaultMaxLiveCallsPerBoot},
		{"-5", DefaultMaxLiveCallsPerBoot},
		{"1", 1},
		{"8", 8},
		{"32", 32},
		{"40", 40},
		{"500", MaxAllowedLiveCallsPerBoot},
		{"999", MaxAllowedLiveCallsPerBoot},
	}
	for _, tc := range cases {
		if got := parseMaxLiveCalls(tc.raw); got != tc.want {
			t.Fatalf("parseMaxLiveCalls(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
	t.Setenv("ARK_MAX_LIVE_CALLS_PER_BOOT", "8")
	if got := MaxLiveCallsFromEnv(); got != 8 {
		t.Fatalf("MaxLiveCallsFromEnv() = %d, want 8", got)
	}
	t.Setenv("ARK_MAX_LIVE_CALLS_PER_BOOT", "")
	if got := MaxLiveCallsFromEnv(); got != DefaultMaxLiveCallsPerBoot {
		t.Fatalf("empty MaxLiveCallsFromEnv() = %d, want %d", got, DefaultMaxLiveCallsPerBoot)
	}
}

func TestRendererDefaultBootCapBlocksSecondArkCall(t *testing.T) {
	imgBytes := tinyJPEG(t)
	var calls atomic.Int32
	r := NewRenderer(project.Store{}, "ark", t.TempDir(), "", "test-key-not-real")
	r.arkGenerate = func(_ context.Context, _, _ string, _ []string) ([]byte, error) {
		calls.Add(1)
		return imgBytes, nil
	}

	req := RenderRequest{Prompt: "test panel", Sketch: 0}
	owner := uuid.NewString()
	first, err := r.Render(context.Background(), owner, req)
	if err != nil || first == nil || first.Source != "ark" {
		t.Fatalf("first call failed: res=%v err=%v", first, err)
	}
	_, err = r.Render(context.Background(), owner, req)
	if !errors.Is(err, ErrQuotaExhausted) {
		t.Fatalf("second call err = %v, want ErrQuotaExhausted", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream called %d times, want 1", calls.Load())
	}
	used, limit := r.LiveCallBudget()
	if used != 1 || limit != 1 {
		t.Fatalf("LiveCallBudget() = (%d, %d), want (1, 1)", used, limit)
	}
}

func TestRendererCustomBootCapConcurrentAndCountsFailures(t *testing.T) {
	imgBytes := tinyJPEG(t)
	var calls atomic.Int32
	r := NewRendererWithLimit(project.Store{}, "ark", t.TempDir(), "", "test-key-not-real", 3)
	r.arkGenerate = func(_ context.Context, _, _ string, _ []string) ([]byte, error) {
		n := calls.Add(1)
		if n == 2 {
			return nil, ErrAmbiguousProvider
		}
		return imgBytes, nil
	}

	req := RenderRequest{Prompt: "concurrent panel", Sketch: 0}
	owner := uuid.NewString()

	const total = 6
	var wg sync.WaitGroup
	var succeeded, quotaRejected, providerFailed atomic.Int32
	for range total {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := r.Render(context.Background(), owner, req)
			switch {
			case err == nil:
				succeeded.Add(1)
			case errors.Is(err, ErrQuotaExhausted):
				quotaRejected.Add(1)
			case errors.Is(err, ErrAmbiguousProvider):
				providerFailed.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()

	if calls.Load() != 3 {
		t.Fatalf("upstream calls = %d, want exactly 3", calls.Load())
	}
	if succeeded.Load() != 2 || providerFailed.Load() != 1 || quotaRejected.Load() != 3 {
		t.Fatalf("counts: ok=%d providerErr=%d quotaErr=%d, want 2/1/3",
			succeeded.Load(), providerFailed.Load(), quotaRejected.Load())
	}
	used, limit := r.LiveCallBudget()
	if used != 3 || limit != 3 {
		t.Fatalf("LiveCallBudget() = (%d, %d), want (3, 3)", used, limit)
	}
}
