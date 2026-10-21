package httpapi

import (
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func TestLimiterAllowsInitially(t *testing.T) {
	l := NewLimiter((&fakeClock{}).now)
	if wait, ok := l.Allow("u1"); !ok || wait != 0 {
		t.Fatalf("Allow = (%v, %v), want (0, true)", wait, ok)
	}
}

func TestLimiterBackoffSequence(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	l := NewLimiter(clk.now)

	// 前 4 次失败不触发等待。
	for i := 0; i < 4; i++ {
		l.Fail("u1")
		if _, ok := l.Allow("u1"); !ok {
			t.Fatalf("blocked after %d failures", i+1)
		}
	}
	// 第 5 次失败 → 1s，随后指数翻倍直至 60s 上限。
	for i, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, time.Minute, time.Minute} {
		l.Fail("u1")
		wait, ok := l.Allow("u1")
		if ok {
			t.Fatalf("failure %d: still allowed", i+5)
		}
		if wait != want {
			t.Fatalf("failure %d: wait = %v, want %v", i+5, wait, want)
		}
		clk.advance(want)
		if _, ok := l.Allow("u1"); !ok {
			t.Fatalf("failure %d: still blocked after waiting %v", i+5, want)
		}
	}
}

func TestLimiterPerUser(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	l := NewLimiter(clk.now)
	for i := 0; i < 5; i++ {
		l.Fail("u1")
	}
	if _, ok := l.Allow("u1"); ok {
		t.Fatal("u1 should be limited")
	}
	if _, ok := l.Allow("u2"); !ok {
		t.Fatal("u2 should not be limited")
	}
}

func TestLimiterSuccessResets(t *testing.T) {
	clk := &fakeClock{t: time.Unix(1000, 0)}
	l := NewLimiter(clk.now)
	for i := 0; i < 5; i++ {
		l.Fail("u1")
	}
	l.Success("u1")
	if _, ok := l.Allow("u1"); !ok {
		t.Fatal("success must clear limiter state")
	}
	for i := 0; i < 4; i++ {
		l.Fail("u1")
	}
	if _, ok := l.Allow("u1"); !ok {
		t.Fatal("counter must restart after success")
	}
}

func TestItoaSecondsRoundsUp(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "1"},
		{100 * time.Millisecond, "1"},
		{time.Second, "1"},
		{1500 * time.Millisecond, "2"},
		{60 * time.Second, "60"},
	} {
		if got := itoaSeconds(tc.d); got != tc.want {
			t.Errorf("itoaSeconds(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}
