package runtimestate

import (
	"sync"
	"testing"
	"time"
)

func TestLegacyMapViewsShareValues(t *testing.T) {
	values := map[string]int{"existing": 1}
	first, second := WrapValues(values), WrapValues(values)
	if second.Get("existing") != 1 {
		t.Fatal("caller entries were not preserved")
	}

	var writes sync.WaitGroup
	for _, view := range []*Map[string, int]{first, second} {
		writes.Go(func() {
			for n := 0; n < 1000; n++ {
				view.Set("shared", 2)
			}
		})
	}
	writes.Wait()

	if values["shared"] != 2 || second.Get("shared") != 2 {
		t.Fatal("updates did not reach all views")
	}
	first.CompareAndDelete("shared", 2)
	if _, ok := second.Load("shared"); ok {
		t.Fatal("deletion did not reach the second view")
	}
}

func TestLegacyStopChannelsFollowGenerations(t *testing.T) {
	firstChannel := make(chan bool)
	channels := map[string]chan bool{"number": firstChannel}
	registry := WrapStopChannels(channels)
	first := registry.Get("number")
	if first == nil || !first.Begin() {
		t.Fatal("existing channel was not attached")
	}
	defer first.Complete()
	close(firstChannel)
	select {
	case <-first.Done():
	case <-time.After(time.Second):
		t.Fatal("existing channel did not stop the generation")
	}
	first.Complete()

	next, err := NewGeneration(registry, "number", time.Second)
	if err != nil || !next.Begin() {
		t.Fatalf("replacement did not start: %v", err)
	}
	defer next.Complete()
	nextChannel := channels["number"]
	if nextChannel == nil || nextChannel == firstChannel {
		t.Fatal("replacement channel was not published")
	}
	select {
	case <-next.Done():
		t.Fatal("old channel stopped the replacement")
	default:
	}
	select {
	case nextChannel <- true:
	case <-time.After(time.Second):
		t.Fatal("replacement channel did not accept stop")
	}
	select {
	case <-next.Done():
	case <-time.After(time.Second):
		t.Fatal("replacement generation did not stop")
	}
	if !registry.CompareAndDelete("number", next) || channels["number"] != nil {
		t.Fatal("generation cleanup left a stale legacy channel")
	}
}
