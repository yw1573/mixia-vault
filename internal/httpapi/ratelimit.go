package httpapi

import (
	"strconv"
	"sync"
	"time"
)

const (
	// limitFreeFails 是触发退避前的免罚失败次数。
	limitFreeFails = 5
	// maxBackoff 是单次退避上限。
	maxBackoff = time.Minute
)

type limitState struct {
	fails     int
	nextAllow time.Time
}

// Limiter 按 userID 记录解锁失败次数并施加指数退避：
// 前 4 次失败不延迟，第 5 次起等待 1s/2s/4s…，上限 60s。
type Limiter struct {
	mu    sync.Mutex
	state map[string]*limitState
	now   func() time.Time
}

func NewLimiter(now func() time.Time) *Limiter {
	return &Limiter{state: make(map[string]*limitState), now: now}
}

// Allow 报告 userID 当前是否可尝试，被限速时返回剩余等待时间。
func (l *Limiter) Allow(userID string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.state[userID]
	if st == nil {
		return 0, true
	}
	if wait := st.nextAllow.Sub(l.now()); wait > 0 {
		return wait, false
	}
	return 0, true
}

// Fail 记录一次失败；达到免罚次数后设置下一次允许时间。
func (l *Limiter) Fail(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.state[userID]
	if st == nil {
		st = &limitState{}
		l.state[userID] = st
	}
	st.fails++
	if st.fails < limitFreeFails {
		return
	}
	exp := st.fails - limitFreeFails
	if exp > 6 {
		// 2^6 = 64s 已超过上限；再大则移位会溢出归零。
		exp = 6
	}
	backoff := time.Second << uint(exp)
	if backoff > maxBackoff {
		backoff = maxBackoff
	}
	st.nextAllow = l.now().Add(backoff)
}

// Success 清除 userID 的失败记录。
func (l *Limiter) Success(userID string) {
	l.mu.Lock()
	delete(l.state, userID)
	l.mu.Unlock()
}

// itoaSeconds 把等待时长向上取整为秒，最小 1 秒，用于 Retry-After。
func itoaSeconds(d time.Duration) string {
	secs := int(d / time.Second)
	if d%time.Second != 0 {
		secs++
	}
	if secs < 1 {
		secs = 1
	}
	return strconv.Itoa(secs)
}
