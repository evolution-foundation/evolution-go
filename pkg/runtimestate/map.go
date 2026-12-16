// Package runtimestate owns the synchronized registries shared by HTTP handlers
// and WhatsApp event goroutines. Locks cover registry access only, never network I/O.
package runtimestate

import "sync"

type Map[K comparable, V comparable] struct {
	mu       sync.RWMutex
	sharedMu *sync.RWMutex
	values   map[K]V
	guards   map[K]*keyGuard
	onSet    func(K, V)
	onDelete func(K)
}

func New[K comparable, V comparable]() *Map[K, V] { return &Map[K, V]{} }

func (m *Map[K, V]) Load(key K) (V, bool) {
	mu := m.valuesMutex()
	mu.RLock()
	defer mu.RUnlock()
	value, ok := m.values[key]
	return value, ok
}

func (m *Map[K, V]) Get(key K) V { value, _ := m.Load(key); return value }

func (m *Map[K, V]) Set(key K, value V) {
	mu := m.valuesMutex()
	mu.Lock()
	defer mu.Unlock()
	if m.values == nil {
		m.values = make(map[K]V)
	}
	m.values[key] = value
	if m.onSet != nil {
		m.onSet(key, value)
	}
}

func (m *Map[K, V]) Delete(key K) {
	mu := m.valuesMutex()
	mu.Lock()
	defer mu.Unlock()
	m.deleteLocked(key)
}

// CompareAndDelete prevents an old client teardown from deleting a newer client.
func (m *Map[K, V]) CompareAndDelete(key K, expected V) bool {
	mu := m.valuesMutex()
	mu.Lock()
	defer mu.Unlock()
	current, ok := m.values[key]
	if !ok || current != expected {
		return false
	}
	m.deleteLocked(key)
	return true
}

func (m *Map[K, V]) deleteLocked(key K) {
	delete(m.values, key)
	if m.onDelete != nil {
		m.onDelete(key)
	}
}

func (m *Map[K, V]) valuesMutex() *sync.RWMutex {
	if m.sharedMu != nil {
		return m.sharedMu
	}
	return &m.mu
}

type keyGuard struct {
	mu    sync.Mutex
	users int
}

// LockKey serializes lifecycle operations for one instance, without holding a
// registry mutex during network I/O. References keep queued users on the same lock.
func (m *Map[K, V]) LockKey(key K) func() {
	m.mu.Lock()
	if m.guards == nil {
		m.guards = make(map[K]*keyGuard)
	}
	guard := m.guards[key]
	if guard == nil {
		guard = &keyGuard{}
		m.guards[key] = guard
	}
	guard.users++
	m.mu.Unlock()
	guard.mu.Lock()
	return func() {
		guard.mu.Unlock()
		m.mu.Lock()
		defer m.mu.Unlock()
		guard.users--
		if guard.users == 0 {
			delete(m.guards, key)
		}
	}
}
