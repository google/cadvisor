// Copyright 2026 Google Inc. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package manager

import (
	"testing"
	"time"

	"github.com/google/cadvisor/lib/watcher"

	"github.com/stretchr/testify/assert"
)

// floodingWatcher behaves like the raw container watcher: its goroutine
// delivers events with a blocking send that is outside the stop select, and
// Stop() is an unbuffered rendezvous with that goroutine.
type floodingWatcher struct {
	stop chan error
}

func (w *floodingWatcher) Start(events chan watcher.ContainerEvent) error {
	w.stop = make(chan error)
	go func() {
		for {
			select {
			case <-w.stop:
				w.stop <- nil
				return
			default:
			}
			events <- watcher.ContainerEvent{EventType: watcher.ContainerDelete, Name: "/unknown"}
		}
	}()
	return nil
}

func (w *floodingWatcher) Stop() error {
	// Give the event goroutine time to block on a full events channel, as it
	// does when many containers stop at once. Without this the goroutine could
	// still reach its stop select before the rendezvous and mask the deadlock.
	time.Sleep(50 * time.Millisecond)
	w.stop <- nil
	return <-w.stop
}

// Stop() must return even when a watcher is blocked sending into a full events
// channel while the manager is shutting down.
func TestStopWhileWatcherBlockedOnEvents(t *testing.T) {
	m := newTestManager()
	m.addContainer(t, "/", "")
	m.eventsChannel = make(chan watcher.ContainerEvent, 16)
	m.containerWatchers = []watcher.ContainerWatcher{&floodingWatcher{}}

	quit := make(chan error)
	assert.NoError(t, m.watchForNewContainers(quit))
	m.quitChannels = append(m.quitChannels, quit)

	// Let the watcher fill the events channel before stopping.
	assert.Eventually(t, func() bool { return len(m.eventsChannel) > 0 }, time.Second, time.Millisecond)

	done := make(chan error, 1)
	go func() { done <- m.Stop() }()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("manager Stop() did not return: watcher blocked sending into the events channel")
	}
}
