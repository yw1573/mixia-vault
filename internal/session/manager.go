package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/yw1573/mixia-vault/internal/vault"
)

// ErrLocked 表示用户没有可用的已解锁 vault 会话。
var ErrLocked = errors.New("vault locked")

// sweepInterval 是空闲会话检查周期；越小越接近精确的空闲锁定时间。
const sweepInterval = 2 * time.Second

type Status struct {
	Exists     bool
	Unlocked   bool
	EntryCount int
	GroupCount int
}

type userVault struct {
	mu           sync.Mutex
	db           *vault.DB
	lastActivity time.Time
}

// Manager 维护每个用户的解锁态。
//
// 锁顺序约定：注册表 mu 与 userVault.mu 永不嵌套持有，
// 因此不存在锁顺序反转；userVault.mu 内再调用 db.Lock()。
type Manager struct {
	mu     sync.RWMutex
	vaults map[string]*userVault
	idle   time.Duration
	now    func() time.Time
}

func NewManager(idle time.Duration, now func() time.Time) *Manager {
	return &Manager{vaults: make(map[string]*userVault), idle: idle, now: now}
}

// Adopt 注册用户的已解锁 DB；替换已有会话时先安全锁定旧 DB，避免旧解锁态泄漏。
// 同一 DB 指针重复注册时保留其解锁态，避免锁死新会话。
func (m *Manager) Adopt(userID string, db *vault.DB) {
	entry := &userVault{db: db, lastActivity: m.now()}
	m.mu.Lock()
	old := m.vaults[userID]
	m.vaults[userID] = entry
	m.mu.Unlock()
	if old != nil {
		lockEntry(old, db)
	}
}

// WithVault 在用户会话锁内执行 fn，并刷新活跃时间。
// 未注册或已锁定时返回 ErrLocked。fn 内不得再次调用 Manager 的锁方法。
func (m *Manager) WithVault(userID string, fn func(*vault.DB) error) error {
	m.mu.RLock()
	uv := m.vaults[userID]
	m.mu.RUnlock()
	if uv == nil {
		return ErrLocked
	}
	uv.mu.Lock()
	defer uv.mu.Unlock()
	if uv.db == nil {
		return ErrLocked
	}
	uv.lastActivity = m.now()
	return fn(uv.db)
}

// Lock 移除并锁定用户会话；幂等。
func (m *Manager) Lock(userID string) {
	m.mu.Lock()
	uv := m.vaults[userID]
	delete(m.vaults, userID)
	m.mu.Unlock()
	if uv != nil {
		lockEntry(uv, nil)
	}
}

// LockAll 原子地清空注册表，再逐一锁定会话。
func (m *Manager) LockAll() {
	m.mu.Lock()
	entries := m.vaults
	m.vaults = make(map[string]*userVault)
	m.mu.Unlock()
	for _, uv := range entries {
		lockEntry(uv, nil)
	}
}

// Status 报告用户是否存在会话。nil DB（测试用）同样视为已解锁，
// 但 WithVault 仍会拒绝。
func (m *Manager) Status(userID string) Status {
	m.mu.RLock()
	uv := m.vaults[userID]
	m.mu.RUnlock()
	if uv == nil {
		return Status{}
	}
	return Status{Exists: true, Unlocked: true}
}

// SetIdle 更新空闲超时；并发安全，下一次 sweep 生效。
func (m *Manager) SetIdle(d time.Duration) {
	m.mu.Lock()
	m.idle = d
	m.mu.Unlock()
}

// Idle 返回当前空闲超时。
func (m *Manager) Idle() time.Duration {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.idle
}

// Start 定期清理空闲会话，直到 ctx 取消。
func (m *Manager) Start(ctx context.Context) {
	t := time.NewTicker(sweepInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.sweep()
		}
	}
}

// sweep 锁定空闲超时的会话。
// 先释放注册表读锁再取 userVault.mu，读取活跃时间时不与其他锁嵌套；
// 删除时按指针身份比对，避免误删并发 Adopt 建立的新会话。
func (m *Manager) sweep() {
	now := m.now()
	m.mu.RLock()
	idle := m.idle
	entries := make(map[string]*userVault, len(m.vaults))
	for id, uv := range m.vaults {
		entries[id] = uv
	}
	m.mu.RUnlock()

	for id, uv := range entries {
		uv.mu.Lock()
		expired := now.Sub(uv.lastActivity) >= idle
		uv.mu.Unlock()
		if !expired {
			continue
		}
		m.mu.Lock()
		removed := m.vaults[id] == uv
		if removed {
			delete(m.vaults, id)
		}
		m.mu.Unlock()
		if removed {
			lockEntry(uv, nil)
		}
	}
}

// lockEntry 在 entry 锁内锁定 DB。keep 为需要保留解锁态的同一 DB 指针
// （Adopt 重复注册场景），此时不锁定。
func lockEntry(uv *userVault, keep *vault.DB) {
	uv.mu.Lock()
	if uv.db != nil && uv.db != keep {
		uv.db.Lock()
		uv.db = nil
	}
	uv.mu.Unlock()
}
