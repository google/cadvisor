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

//go:build linux

package vfs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

var sampleStatfs = syscall.Statfs_t{Frsize: 4096, Blocks: 100, Bfree: 40, Bavail: 30, Files: 1000, Ffree: 900}

// stubStatfs replaces the syscall and the timeout for one test.
// A path left in hung would break the next test, so it is reported and cleared.
func stubStatfs(t *testing.T, f func(string, *syscall.Statfs_t) error, timeout time.Duration) {
	t.Helper()
	origStatfs, origTimeout := statfs, statfsTimeout
	statfs, statfsTimeout = f, timeout
	t.Cleanup(func() {
		statfs, statfsTimeout = origStatfs, origTimeout
		hungLock.Lock()
		defer hungLock.Unlock()
		if len(hung) != 0 {
			t.Errorf("%d paths left in hung", len(hung))
			clear(hung)
		}
	})
}

func TestGetVfsStats(t *testing.T) {
	stubStatfs(t, func(_ string, s *syscall.Statfs_t) error {
		*s = sampleStatfs
		return nil
	}, 2*time.Second)

	total, free, avail, inodes, inodesFree, err := GetVfsStats("/mnt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := [5]uint64{total, free, avail, inodes, inodesFree}
	want := [5]uint64{409600, 163840, 122880, 1000, 900}
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGetVfsStatsError(t *testing.T) {
	errStatfs := errors.New("statfs failed")
	stubStatfs(t, func(string, *syscall.Statfs_t) error { return errStatfs }, 2*time.Second)

	total, free, avail, inodes, inodesFree, err := GetVfsStats("/mnt")
	if !errors.Is(err, errStatfs) {
		t.Errorf("got error %v, want %v", err, errStatfs)
	}
	if got := [5]uint64{total, free, avail, inodes, inodesFree}; got != [5]uint64{} {
		t.Errorf("got %v, want all zero", got)
	}
}

// TestGetVfsStatsTimeout runs with fake time: the stub returns at 50 ms, after
// the 10 ms timeout, so the caller must get context.DeadlineExceeded with zero
// values while the worker still finishes and exits without touching them.
// With -race this fails on the old code, which wrote the named results from
// the worker.
func TestGetVfsStatsTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stubStatfs(t, func(_ string, s *syscall.Statfs_t) error {
			time.Sleep(50 * time.Millisecond)
			*s = sampleStatfs
			return nil
		}, 10*time.Millisecond)

		total, free, avail, inodes, inodesFree, err := GetVfsStats("/mnt")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got error %v, want context.DeadlineExceeded", err)
		}
		if got := [5]uint64{total, free, avail, inodes, inodesFree}; got != [5]uint64{} {
			t.Errorf("got %v, want all zero", got)
		}

		// Let the worker's statfs return and the worker exit before the bubble ends.
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		if n := hungPaths(); n != 0 {
			t.Errorf("%d paths still marked hung after the statfs returned", n)
		}
	})
}

func hungPaths() int {
	hungLock.Lock()
	defer hungLock.Unlock()
	return len(hung)
}

// stubHungStatfs makes statfs on path block until release is closed and counts the calls on path.
func stubHungStatfs(t *testing.T, path string, release <-chan struct{}) *atomic.Int32 {
	t.Helper()
	var runs atomic.Int32
	stubStatfs(t, func(p string, s *syscall.Statfs_t) error {
		if p == path {
			runs.Add(1)
			<-release
		}
		*s = sampleStatfs
		return nil
	}, 10*time.Millisecond)
	return &runs
}

func TestGetVfsStatsWaitsForHungStatfs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		runs := stubHungStatfs(t, "/stuck", release)

		// Only the first call starts a statfs; the later ones wait for it and time out.
		for range 3 {
			if _, _, _, _, _, err := GetVfsStats("/stuck"); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("got error %v, want context.DeadlineExceeded", err)
			}
		}
		if n := runs.Load(); n != 1 {
			t.Errorf("statfs ran %d times on /stuck, want 1", n)
		}

		if total, _, _, _, _, err := GetVfsStats("/healthy"); err != nil || total != 409600 {
			t.Errorf("/healthy: got total %d and error %v, want 409600 and no error", total, err)
		}

		close(release)
		synctest.Wait()
		if n := hungPaths(); n != 0 {
			t.Errorf("%d paths still marked hung after the statfs returned", n)
		}
		if total, _, _, _, _, err := GetVfsStats("/stuck"); err != nil || total != 409600 {
			t.Errorf("/stuck after release: got total %d and error %v, want 409600 and no error", total, err)
		}
		if n := runs.Load(); n != 2 {
			t.Errorf("statfs ran %d times on /stuck, want 2", n)
		}
	})
}

// Calls already running when a filesystem hangs each keep a statfs; later calls start none.
func TestGetVfsStatsConcurrentTimeouts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		runs := stubHungStatfs(t, "/stuck", release)

		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				if _, _, _, _, _, err := GetVfsStats("/stuck"); !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("got error %v, want context.DeadlineExceeded", err)
				}
			})
		}
		wg.Wait()
		if n := hungPaths(); n != 1 {
			t.Errorf("%d paths marked hung, want 1", n)
		}
		if _, _, _, _, _, err := GetVfsStats("/stuck"); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got error %v, want context.DeadlineExceeded", err)
		}
		if n := runs.Load(); n != 4 {
			t.Errorf("statfs ran %d times on /stuck, want 4", n)
		}

		close(release)
		synctest.Wait()
		if n := hungPaths(); n != 0 {
			t.Errorf("%d paths still marked hung after the statfs returned", n)
		}
	})
}

// A statfs that returns at the moment its caller times out must not stay marked hung.
func TestGetVfsStatsReturnsAtTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stubStatfs(t, func(_ string, s *syscall.Statfs_t) error {
			time.Sleep(10 * time.Millisecond)
			*s = sampleStatfs
			return nil
		}, 10*time.Millisecond)

		for range 100 {
			GetVfsStats("/mnt")
			synctest.Wait()
			if n := hungPaths(); n != 0 {
				t.Errorf("%d paths still marked hung after the statfs returned", n)
				return
			}
		}
	})
}

// While two timed-out statfs calls on a path are stuck, the path stays marked
// until both have returned, in either order.
func TestGetVfsStatsKeepsMarkUntilAllReturn(t *testing.T) {
	for _, first := range []int{0, 1} {
		t.Run(fmt.Sprintf("statfs %d returns first", first), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				releases := []chan struct{}{make(chan struct{}), make(chan struct{})}
				var runs atomic.Int32
				stubStatfs(t, func(_ string, s *syscall.Statfs_t) error {
					if i := int(runs.Add(1)) - 1; i < len(releases) {
						<-releases[i]
					}
					*s = sampleStatfs
					return nil
				}, 10*time.Millisecond)

				// The second call starts at 5 ms, before the first times out, so both run a statfs.
				var wg sync.WaitGroup
				wg.Go(func() { GetVfsStats("/stuck") })
				time.Sleep(5 * time.Millisecond)
				wg.Go(func() { GetVfsStats("/stuck") })
				wg.Wait()

				// One call is waiting when a statfs returns; another starts after.
				call := func(when string) {
					if _, _, _, _, _, err := GetVfsStats("/stuck"); !errors.Is(err, context.DeadlineExceeded) {
						t.Errorf("%s: got error %v, want context.DeadlineExceeded", when, err)
					}
				}
				wg.Go(func() { call("waiting when one returned") })
				time.Sleep(time.Millisecond)
				close(releases[first])
				synctest.Wait()
				call("after one returned")
				wg.Wait()
				if n := runs.Load(); n != 2 {
					t.Errorf("after one returned: statfs ran %d times, want 2", n)
				}

				close(releases[1-first])
				synctest.Wait()
				if _, _, _, _, _, err := GetVfsStats("/stuck"); err != nil {
					t.Errorf("after both returned: got error %v, want none", err)
				}
				if n := runs.Load(); n != 3 {
					t.Errorf("after both returned: statfs ran %d times, want 3", n)
				}
			})
		})
	}
}

// A call that waits for a hung statfs keeps its own deadline, and runs its own
// statfs with the time left once the hung one returns.
func TestGetVfsStatsWaitUsesOwnTimeout(t *testing.T) {
	for _, tc := range []struct {
		releaseAfter time.Duration // how long the second call waits
		wantErr      error
	}{
		{releaseAfter: 2 * time.Millisecond, wantErr: nil},
		{releaseAfter: 8 * time.Millisecond, wantErr: context.DeadlineExceeded},
	} {
		t.Run(fmt.Sprintf("release after %v", tc.releaseAfter), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				release := make(chan struct{})
				var runs atomic.Int32
				stubStatfs(t, func(_ string, s *syscall.Statfs_t) error {
					if runs.Add(1) == 1 {
						<-release
					} else {
						time.Sleep(5 * time.Millisecond)
					}
					*s = sampleStatfs
					return nil
				}, 10*time.Millisecond)

				GetVfsStats("/stuck")
				time.AfterFunc(tc.releaseAfter, func() { close(release) })
				total, _, _, _, _, err := GetVfsStats("/stuck")
				if !errors.Is(err, tc.wantErr) || (err == nil && total != 409600) {
					t.Errorf("got total %d and error %v, want error %v", total, err, tc.wantErr)
				}
				if n := runs.Load(); n != 2 {
					t.Errorf("statfs ran %d times, want 2", n)
				}
				time.Sleep(10 * time.Millisecond)
				synctest.Wait()
			})
		})
	}
}
