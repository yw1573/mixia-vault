package secure

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
)

type Options struct {
	Length           int  `json:"length"`
	Lower            bool `json:"lower"`
	Upper            bool `json:"upper"`
	Digits           bool `json:"digits"`
	Symbols          bool `json:"symbols"`
	ExcludeAmbiguous bool `json:"excludeAmbiguous"`
	AvoidRepeats     bool `json:"avoidRepeats"`
}

const (
	lowerChars  = "abcdefghijklmnopqrstuvwxyz"
	upperChars  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digitChars  = "0123456789"
	symbolChars = "!@#$%^&*()_+-=[]{}|;:,.<>?"
)

// maxAttempts 限制 AvoidRepeats 重试次数，防止理论上的死循环。
const maxAttempts = 100

func Generate(o Options) (string, error) {
	sets, err := charsetSets(o)
	if err != nil {
		return "", err
	}
	attempts := 1
	if o.AvoidRepeats {
		attempts = maxAttempts
	}
	for i := 0; i < attempts; i++ {
		out, err := build(sets, o.Length)
		if err != nil {
			return "", err
		}
		if !o.AvoidRepeats || !hasAdjacentRepeat(out) {
			return string(out), nil
		}
		// 洗牌后仍有相邻重复：对同一 multiset 贪心重排（频次约束下必有解）。
		arranged, ok, err := arrange(out)
		if err != nil {
			return "", err
		}
		if ok {
			return string(arranged), nil
		}
	}
	return "", errors.New("cannot avoid repeated characters")
}

// charsetSets 校验选项并返回启用的字符集（已按需去除歧义字符）。
func charsetSets(o Options) ([]string, error) {
	if o.Length < 8 || o.Length > 128 {
		return nil, errors.New("length must be 8..128")
	}
	var sets []string
	if o.Lower {
		sets = append(sets, lowerChars)
	}
	if o.Upper {
		sets = append(sets, upperChars)
	}
	if o.Digits {
		sets = append(sets, digitChars)
	}
	if o.Symbols {
		sets = append(sets, symbolChars)
	}
	if len(sets) == 0 {
		return nil, errors.New("no character set selected")
	}
	if o.Length < len(sets) {
		return nil, errors.New("length smaller than selected character classes")
	}
	if o.ExcludeAmbiguous {
		for i := range sets {
			sets[i] = strings.NewReplacer("0", "", "O", "", "1", "", "l", "", "I", "").Replace(sets[i])
		}
	}
	return sets, nil
}

// build 生成密码：每个选中字符类至少 1 个字符，其余随机取自全体，最后 Fisher-Yates 洗牌。
func build(sets []string, length int) ([]byte, error) {
	out := make([]byte, 0, length)
	for _, set := range sets {
		c, err := pick(set)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	all := strings.Join(sets, "")
	for len(out) < length {
		c, err := pick(all)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := shuffle(out); err != nil {
		return nil, err
	}
	return out, nil
}

// arrange 贪心重排：每步取可用（不等于前一个）中剩余频次最多的字符，
// 同频随机挑选。max频次 ≤ (n+1)/2 时必有解，否则 ok=false。
func arrange(b []byte) ([]byte, bool, error) {
	counts := make(map[byte]int, len(b))
	for _, c := range b {
		counts[c]++
	}
	out := make([]byte, 0, len(b))
	prev := byte(0)
	for k := 0; k < len(b); k++ {
		var best byte
		bestCount := -1
		ties := make([]byte, 0, 2)
		for c, cnt := range counts {
			if cnt == 0 || c == prev {
				continue
			}
			switch {
			case cnt > bestCount:
				best, bestCount = c, cnt
				ties = ties[:0]
				ties = append(ties, c)
			case cnt == bestCount:
				ties = append(ties, c)
			}
		}
		if bestCount < 0 {
			return nil, false, nil
		}
		if len(ties) > 1 {
			n, err := pick(string(ties))
			if err != nil {
				return nil, false, err
			}
			best = n
		}
		out = append(out, best)
		counts[best]--
		prev = best
	}
	return out, true, nil
}

func hasAdjacentRepeat(b []byte) bool {
	for i := 1; i < len(b); i++ {
		if b[i] == b[i-1] {
			return true
		}
	}
	return false
}

// pick 用 crypto/rand 拒绝采样从 set 中等概率取一个字符。
func pick(set string) (byte, error) {
	if set == "" {
		return 0, errors.New("empty charset")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
	if err != nil {
		return 0, err
	}
	return set[n.Int64()], nil
}

// shuffle Fisher-Yates 洗牌，随机源为 crypto/rand。
func shuffle(b []byte) error {
	for i := len(b) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return err
		}
		j := int(n.Int64())
		b[i], b[j] = b[j], b[i]
	}
	return nil
}
