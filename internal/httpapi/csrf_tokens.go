package httpapi

import (
	"crypto/sha256"
	"sync"
	"time"
)

// issuedTokenTTL 是服务端记录的 CSRF 令牌有效期，略长于典型页面会话。
const issuedTokenTTL = 24 * time.Hour

type issuedToken struct {
	userID string
	at     time.Time
}

// issuedTokenStore 记录本进程签发给每个用户的 CSRF 令牌。
// 用途：令牌与签发时的用户绑定，只有为该用户签发且在有效期内的令牌才能通过校验；
// 用户 A 的令牌不能用于用户 B 的请求（含 WebView 不转发 Cookie 时仅凭请求头的场景）。
type issuedTokenStore struct {
	mu     sync.Mutex
	seen   map[[32]byte]issuedToken
	lastGC time.Time
}

var issuedTokens = &issuedTokenStore{seen: make(map[[32]byte]issuedToken)}

func tokenKey(token string) [32]byte { return sha256.Sum256([]byte(token)) }

func (s *issuedTokenStore) Add(token, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.seen[tokenKey(token)] = issuedToken{userID: userID, at: now}
	if now.Sub(s.lastGC) > time.Hour {
		for k, rec := range s.seen {
			if now.Sub(rec.at) > issuedTokenTTL {
				delete(s.seen, k)
			}
		}
		s.lastGC = now
	}
}

// Valid 报告 token 是否为本服务签发给 userID 且在有效期内的令牌。
func (s *issuedTokenStore) Valid(token, userID string) bool {
	if userID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.seen[tokenKey(token)]
	return ok && rec.userID == userID && time.Since(rec.at) <= issuedTokenTTL
}
