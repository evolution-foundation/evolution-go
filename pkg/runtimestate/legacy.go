package runtimestate

import "sync"

// Independently constructed services can wrap the same Go map.
var legacyMapMu sync.RWMutex

// WrapValues keeps the caller's backing map shared between old constructors.
// Callers must not access the raw map concurrently with service operations.
func WrapValues[K comparable, V comparable](values map[K]V) *Map[K, V] {
	return &Map[K, V]{sharedMu: &legacyMapMu, values: values}
}

// WrapStopChannels publishes one legacy channel per connection generation.
// Callers must not mutate the channel map concurrently with service operations.
func WrapStopChannels(channels map[string]chan bool) *Map[string, *StopSignal] {
	if channels == nil {
		return New[string, *StopSignal]()
	}

	legacyMapMu.RLock()
	defer legacyMapMu.RUnlock()
	signals := make(map[string]*StopSignal, len(channels))
	for id, channel := range channels {
		if channel != nil {
			signal := NewStopSignal()
			signal.legacy = channel
			signals[id] = signal
		}
	}
	return &Map[string, *StopSignal]{
		sharedMu: &legacyMapMu,
		values:   signals,
		onSet: func(id string, signal *StopSignal) {
			if signal == nil {
				channels[id] = nil
				return
			}
			signal.legacy = make(chan bool, 1)
			channels[id] = signal.legacy
		},
		onDelete: func(id string) {
			delete(channels, id)
		},
	}
}
