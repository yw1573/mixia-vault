package httpapi

import (
	"crypto/sha256"
	"sync"
	"time"
)

// issuedTokenTTL 是服务端记录的 CSRF 令牌有效期，略长于典型页面会话。
const issuedTokenTTL = 24 * time.Hour

// issuedTokenStore 记录本进程签发过的 CSRF 令牌。
// 用途：当浏览器/WebView 不保存 Cookie 时，仍可校验请求头中的令牌确实由本服务签发，
// 而不必放宽为"任意非空头值"。
type issuedTokenStore struct {
	mu     sync.Mutex
	seen   map[[32]byte]time.Time
	lastGC time.Time
}

var issuedTokens = &issuedTokenStore{seen: make(map[[32]byte]time.Time)}

func tokenKey(token string) [32]byte { return sha256.Sum256([]byte(token)) }

func (s *issuedTokenStore) Add(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.seen[tokenKey(token)] = now
	if now.Sub(s.lastGC) > time.Hour {
		for k, t := range s.seen {
			if now.Sub(t) > issuedTokenTTL {
				delete(s.seen, k)
			}
		}
		s.lastGC = now
	}
}

func (s *issuedTokenStore) Valid(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.seen[tokenKey(token)]
	return ok && time.Since(t) <= issuedTokenTTL
}
