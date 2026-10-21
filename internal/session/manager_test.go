package session

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yw1573/mixia-vault/internal/vault"
)

// testOptions 使用低 KDF 参数，避免测试耗时。
func testOptions() vault.CreateOptions {
	return vault.CreateOptions{Iterations: 1, MemoryBytes: 1 << 20, Parallelism: 1}
}

func newTestDB(t *testing.T) *vault.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := vault.Create(path, []byte("test-password"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Lock)
	return db
}

func TestIdleLock(t *testing.T) {
	now := time.Unix(0, 0)
	m := NewManager(time.Minute, func() time.Time { return now })
	m.Adopt("u1", nil)
	if !m.Status("u1").Unlocked {
		t.Fatal("should be unlocked")
	}
	now = now.Add(2 * time.Minute)
	m.sweep()
	if m.Status("u1").Unlocked {
		t.Fatal("should be locked")
	}
}

func TestWithVaultUnknownUser(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	err := m.WithVault("nobody", func(*vault.DB) error { return nil })
	if err != ErrLocked {
		t.Fatalf("err = %v", err)
	}
}

func TestStartStopsOnContext(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Start(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Start did not stop")
	}
}

func TestWithVaultRunsFn(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	db := newTestDB(t)
	m.Adopt("u1", db)

	called := false
	err := m.WithVault("u1", func(got *vault.DB) error {
		called = true
		if got != db {
			t.Errorf("got %p, want %p", got, db)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !called {
		t.Fatal("fn not called")
	}

	sentinel := errors.New("boom")
	if err := m.WithVault("u1", func(*vault.DB) error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want sentinel", err)
	}
}

func TestWithVaultNilDB(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	m.Adopt("u1", nil)

	st := m.Status("u1")
	if !st.Exists || !st.Unlocked {
		t.Fatalf("status = %+v", st)
	}
	if err := m.WithVault("u1", func(*vault.DB) error { return nil }); err != ErrLocked {
		t.Fatalf("err = %v", err)
	}
}

func TestLockRemovesAndLocksDB(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	db := newTestDB(t)
	m.Adopt("u1", db)

	m.Lock("u1")
	if st := m.Status("u1"); st.Exists || st.Unlocked {
		t.Fatalf("status = %+v", st)
	}
	if err := m.WithVault("u1", func(*vault.DB) error { return nil }); err != ErrLocked {
		t.Fatalf("err = %v", err)
	}
	if err := db.Save(); err != vault.ErrLocked {
		t.Fatalf("save err = %v, want ErrLocked", err)
	}
	// 幂等：重复锁定不 panic。
	m.Lock("u1")
	m.Lock("never-adopted")
}

func TestLockAll(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	db1, db2 := newTestDB(t), newTestDB(t)
	m.Adopt("u1", db1)
	m.Adopt("u2", db2)

	m.LockAll()

	for _, id := range []string{"u1", "u2"} {
		if st := m.Status(id); st.Exists {
			t.Fatalf("%s still exists", id)
		}
	}
	if err := db1.Save(); err != vault.ErrLocked {
		t.Fatalf("db1 save err = %v", err)
	}
	if err := db2.Save(); err != vault.ErrLocked {
		t.Fatalf("db2 save err = %v", err)
	}
	// 空管理器上调用也应安全。
	m.LockAll()
}

func TestStatusUnknownUser(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	if st := m.Status("nobody"); st.Exists || st.Unlocked {
		t.Fatalf("status = %+v", st)
	}
}

func TestAdoptReplacesAndLocksOld(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	oldDB := newTestDB(t)
	m.Adopt("u1", oldDB)

	newDB := newTestDB(t)
	m.Adopt("u1", newDB)

	var got *vault.DB
	if err := m.WithVault("u1", func(db *vault.DB) error {
		got = db
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got != newDB {
		t.Fatalf("got %p, want new %p", got, newDB)
	}
	if err := oldDB.Save(); err != vault.ErrLocked {
		t.Fatalf("old save err = %v, want ErrLocked", err)
	}
}

func TestAdoptSameDBTwiceKeepsUnlocked(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	db := newTestDB(t)
	m.Adopt("u1", db)
	m.Adopt("u1", db)

	var got *vault.DB
	if err := m.WithVault("u1", func(db *vault.DB) error {
		got = db
		return nil
	}); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if got != db {
		t.Fatalf("got %p, want %p", got, db)
	}
}

// TestLockWaitsForInFlightWithVault 确定性验证 Lock 会等待进行中的 WithVault。
func TestLockWaitsForInFlightWithVault(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	m.Adopt("u1", newTestDB(t))

	started := make(chan struct{})
	release := make(chan struct{})
	aDone := make(chan error, 1)
	go func() {
		aDone <- m.WithVault("u1", func(*vault.DB) error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	bDone := make(chan struct{})
	go func() {
		m.Lock("u1")
		close(bDone)
	}()

	select {
	case <-bDone:
		t.Fatal("Lock returned while WithVault in flight")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	if err := <-aDone; err != nil {
		t.Fatalf("WithVault err = %v", err)
	}
	select {
	case <-bDone:
	case <-time.After(time.Second):
		t.Fatal("Lock did not return after WithVault finished")
	}
	if err := m.WithVault("u1", func(*vault.DB) error { return nil }); err != ErrLocked {
		t.Fatalf("err = %v, want ErrLocked", err)
	}
}

// TestAdoptWaitsForInFlightWithVault 确定性验证替换会话会等待进行中的 WithVault，
// 随后锁定旧 DB。
func TestAdoptWaitsForInFlightWithVault(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	oldDB := newTestDB(t)
	m.Adopt("u1", oldDB)
	newDB := newTestDB(t)

	started := make(chan struct{})
	release := make(chan struct{})
	aDone := make(chan error, 1)
	var usedDB *vault.DB
	go func() {
		aDone <- m.WithVault("u1", func(db *vault.DB) error {
			usedDB = db
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	adoptDone := make(chan struct{})
	go func() {
		m.Adopt("u1", newDB)
		close(adoptDone)
	}()

	select {
	case <-adoptDone:
		t.Fatal("Adopt returned while WithVault in flight")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	if err := <-aDone; err != nil {
		t.Fatalf("WithVault err = %v", err)
	}
	if usedDB != oldDB {
		t.Fatalf("WithVault used %p, want old %p", usedDB, oldDB)
	}
	select {
	case <-adoptDone:
	case <-time.After(time.Second):
		t.Fatal("Adopt did not return after WithVault finished")
	}
	if err := oldDB.Save(); err != vault.ErrLocked {
		t.Fatalf("old save err = %v, want ErrLocked", err)
	}
	var got *vault.DB
	if err := m.WithVault("u1", func(db *vault.DB) error {
		got = db
		return nil
	}); err != nil {
		t.Fatalf("err = %v", err)
	}
	if got != newDB {
		t.Fatalf("got %p, want new %p", got, newDB)
	}
}

func TestSweepLocksOnlyIdleUsers(t *testing.T) {
	now := time.Unix(0, 0)
	m := NewManager(time.Minute, func() time.Time { return now })
	m.Adopt("idle", newTestDB(t))
	m.Adopt("active", newTestDB(t))

	// active 在 30s 时活跃，刷新时间戳。
	now = now.Add(30 * time.Second)
	if err := m.WithVault("active", func(*vault.DB) error { return nil }); err != nil {
		t.Fatal(err)
	}

	// 再过 40s：idle 已 70s 未活动，active 仅 40s。
	now = now.Add(40 * time.Second)
	m.sweep()
	if st := m.Status("idle"); st.Exists || st.Unlocked {
		t.Fatalf("idle status = %+v", st)
	}
	if st := m.Status("active"); !st.Exists || !st.Unlocked {
		t.Fatalf("active status = %+v", st)
	}
	if err := m.WithVault("active", func(*vault.DB) error { return nil }); err != nil {
		t.Fatal(err)
	}

	// active 也超过空闲阈值后应被锁定。
	now = now.Add(61 * time.Second)
	m.sweep()
	if st := m.Status("active"); st.Exists {
		t.Fatalf("active status = %+v", st)
	}
}

func TestConcurrentAccess(t *testing.T) {
	m := NewManager(time.Minute, time.Now)
	m.Adopt("u1", newTestDB(t))

	// 预先创建数据库，避免在测试 goroutine 中调用 t.Fatal/临时目录。
	pool := make([]*vault.DB, 20)
	for i := range pool {
		pool[i] = newTestDB(t)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				err := m.WithVault("u1", func(*vault.DB) error { return nil })
				if err != nil && err != ErrLocked {
					t.Errorf("err = %v", err)
					return
				}
				m.sweep()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < len(pool); j++ {
			m.Adopt("u1", pool[j])
			m.LockAll()
		}
	}()
	wg.Wait()
}
