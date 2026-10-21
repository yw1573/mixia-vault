package secure

import (
	"crypto/rand"
	"errors"
	"strings"
	"testing"
)

func TestGenerateHonorsEveryEnabledClass(t *testing.T) {
	// 多轮抽样：每个启用的字符类至少出现一次。
	for i := 0; i < 100; i++ {
		pw, err := Generate(Options{Length: 16, Lower: true, Upper: true, Digits: true, Symbols: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(pw) != 16 {
			t.Fatalf("len = %d", len(pw))
		}
		if !strings.ContainsAny(pw, "abcdefghijklmnopqrstuvwxyz") ||
			!strings.ContainsAny(pw, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") ||
			!strings.ContainsAny(pw, "0123456789") ||
			!strings.ContainsAny(pw, "!@#$%^&*()_+-=[]{}|;:,.<>?") {
			t.Fatalf("missing class: %s", pw)
		}
	}
}

func TestGenerateRejectsNoCharsets(t *testing.T) {
	if _, err := Generate(Options{Length: 16}); err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateRejectsBadLength(t *testing.T) {
	if _, err := Generate(Options{Length: 7, Lower: true}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := Generate(Options{Length: 129, Lower: true}); err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateAcceptsLengthBounds(t *testing.T) {
	for _, n := range []int{8, 128} {
		pw, err := Generate(Options{Length: n, Lower: true})
		if err != nil {
			t.Fatalf("length %d: %v", n, err)
		}
		if len(pw) != n {
			t.Fatalf("len = %d, want %d", len(pw), n)
		}
	}
}

func TestGenerateExcludeAmbiguous(t *testing.T) {
	for i := 0; i < 100; i++ {
		pw, err := Generate(Options{
			Length: 24, Lower: true, Upper: true, Digits: true, Symbols: true,
			ExcludeAmbiguous: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(pw, "0O1lI") {
			t.Fatalf("ambiguous char in %s", pw)
		}
		if !strings.ContainsAny(pw, "abcdefghijkmnopqrstuvwxyz") ||
			!strings.ContainsAny(pw, "ABCDEFGHJKLMNPQRSTUVWXYZ") ||
			!strings.ContainsAny(pw, "23456789") ||
			!strings.ContainsAny(pw, "!@#$%^&*()_+-=[]{}|;:,.<>?") {
			t.Fatalf("missing class: %s", pw)
		}
	}
}

func TestGenerateAvoidRepeats(t *testing.T) {
	for i := 0; i < 100; i++ {
		pw, err := Generate(Options{
			Length: 16, Lower: true, Upper: true, Digits: true, Symbols: true,
			AvoidRepeats: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if hasAdjacentRepeatStr(pw) {
			t.Fatalf("adjacent repeat: %s", pw)
		}
	}
}

// 最小长度边界：length=8 下四类全开 + AvoidRepeats。
func TestGenerateAvoidRepeatsMinLength(t *testing.T) {
	for i := 0; i < 50; i++ {
		pw, err := Generate(Options{
			Length: 8, Lower: true, Upper: true, Digits: true, Symbols: true,
			AvoidRepeats: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(pw) != 8 {
			t.Fatalf("len = %d", len(pw))
		}
		if hasAdjacentRepeatStr(pw) {
			t.Fatalf("adjacent repeat: %s", pw)
		}
	}
}

// 单字符类 + 长密码：走重排兜底路径。
func TestGenerateAvoidRepeatsSingleClass(t *testing.T) {
	for i := 0; i < 50; i++ {
		pw, err := Generate(Options{Length: 64, Lower: true, AvoidRepeats: true})
		if err != nil {
			t.Fatal(err)
		}
		if hasAdjacentRepeatStr(pw) {
			t.Fatalf("adjacent repeat: %s", pw)
		}
	}
}

// errReader 恒失败的随机源，用于覆盖错误传播路径。
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("rand unavailable") }

func breakRand(t *testing.T) {
	t.Helper()
	orig := rand.Reader
	rand.Reader = errReader{}
	t.Cleanup(func() { rand.Reader = orig })
}

func TestPickEmptyCharset(t *testing.T) {
	if _, err := pick(""); err == nil {
		t.Fatal("expected error")
	}
}

func TestGeneratePropagatesRandError(t *testing.T) {
	breakRand(t)
	if _, err := Generate(Options{Length: 16, Lower: true}); err == nil {
		t.Fatal("expected error")
	}
}

func TestShuffleRandError(t *testing.T) {
	breakRand(t)
	if err := shuffle([]byte("abc")); err == nil {
		t.Fatal("expected error")
	}
}

func TestArrangeNoSolution(t *testing.T) {
	// "aaa"：某字符频次 3 > (3+1)/2，无合法无相邻重复排列。
	if _, ok, err := arrange([]byte("aaa")); err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestArrangeRandError(t *testing.T) {
	breakRand(t)
	// "aabbc"：a、b 同频次，首步需随机 tie-break。
	if _, _, err := arrange([]byte("aabbc")); err == nil {
		t.Fatal("expected error")
	}
}

func hasAdjacentRepeatStr(s string) bool {
	for i := 1; i < len(s); i++ {
		if s[i] == s[i-1] {
			return true
		}
	}
	return false
}
