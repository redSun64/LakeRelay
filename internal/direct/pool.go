package direct

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/redSun64/LakeRelay/internal/model"
)

type poolKey struct{ workspace, id string }
type poolEntry struct {
	db          *sql.DB
	fingerprint [32]byte
	limit       int
	users       int
	timer       *time.Timer
}

// Pools belongs to one server. Its zero value is ready for concurrent use.
type Pools struct {
	mu      sync.Mutex
	entries map[poolKey]*poolEntry
	closed  bool
}

func (p *Pools) acquire(c model.Connection, password string) (*sql.DB, func(), error) {
	driver, dsn, err := target(c, password)
	if err != nil {
		return nil, nil, err
	}
	key := poolKey{c.WorkspaceID, c.ID}
	fingerprint := sha256.Sum256([]byte(driver + "\x00" + dsn))
	limit := c.PoolSize
	if limit <= 0 {
		limit = 8
	}
	var old *sql.DB
	defer func() {
		if old != nil {
			old.Close()
		}
	}()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, nil, errors.New("direct pools closed")
	}
	if p.entries == nil {
		p.entries = make(map[poolKey]*poolEntry)
	}
	e := p.entries[key]
	if e == nil || e.fingerprint != fingerprint || e.limit != limit {
		// sql.Open is lazy. Network I/O starts at BeginTx outside the lock.
		db, err := sql.Open(driver, dsn)
		if err != nil {
			return nil, nil, err
		}
		db.SetMaxOpenConns(limit)
		db.SetMaxIdleConns(min(3, limit))
		db.SetConnMaxIdleTime(5 * time.Minute)
		db.SetConnMaxLifetime(30 * time.Minute)
		old = p.retire(key)
		e = &poolEntry{db: db, fingerprint: fingerprint, limit: limit}
		p.entries[key] = e
	}
	e.users++
	return e.db, func() { p.release(key, e) }, nil
}

// A retired generation remains usable by queries that already acquired it.
func (p *Pools) release(key poolKey, e *poolEntry) {
	p.mu.Lock()
	e.users--
	if e.users != 0 {
		p.mu.Unlock()
		return
	}
	if p.entries[key] != e {
		p.mu.Unlock()
		e.db.Close()
		return
	}
	if e.timer != nil {
		e.timer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(30*time.Minute, func() {
		p.mu.Lock()
		if p.entries[key] != e || e.users != 0 || e.timer != timer {
			p.mu.Unlock()
			return
		}
		delete(p.entries, key)
		p.mu.Unlock()
		e.db.Close()
	})
	e.timer = timer
	p.mu.Unlock()
}

// Caller holds mu and closes the returned idle pool after unlocking.
func (p *Pools) retire(key poolKey) *sql.DB {
	if e := p.entries[key]; e != nil {
		delete(p.entries, key)
		if e.timer != nil {
			e.timer.Stop()
		}
		if e.users == 0 {
			return e.db
		}
	}
	return nil
}

func (p *Pools) Invalidate(workspace, id string) {
	p.mu.Lock()
	db := p.retire(poolKey{workspace, id})
	p.mu.Unlock()
	if db != nil {
		db.Close()
	}
}

func (p *Pools) Stats(workspace, id string) (sql.DBStats, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.entries[poolKey{workspace, id}]; e != nil {
		return e.db.Stats(), true
	}
	return sql.DBStats{}, false
}

func (p *Pools) Close() { p.drain("", true) }

func (p *Pools) InvalidateWorkspace(workspace string) { p.drain(workspace, false) }

func (p *Pools) drain(workspace string, all bool) {
	var idle []*sql.DB
	p.mu.Lock()
	if all {
		p.closed = true
	}
	for k := range p.entries {
		if all || k.workspace == workspace {
			if db := p.retire(k); db != nil {
				idle = append(idle, db)
			}
		}
	}
	p.mu.Unlock()
	for _, db := range idle {
		db.Close()
	}
}
