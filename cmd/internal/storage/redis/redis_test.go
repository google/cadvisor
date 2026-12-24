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

package redis

import (
	"bufio"
	"flag"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeRedis accepts one connection and reports the first command it receives,
// replying +OK. It reports nil if no command arrives within timeout.
func fakeRedis(t *testing.T, timeout time.Duration) (addr string, first <-chan []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	ch := make(chan []string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			ch <- nil
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(timeout))
		r := bufio.NewReader(conn)
		line, err := r.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "*") {
			ch <- nil
			return
		}
		n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
		cmd := make([]string, 0, n)
		for i := 0; i < n; i++ {
			if _, err := r.ReadString('\n'); err != nil { // $<len>
				ch <- nil
				return
			}
			arg, err := r.ReadString('\n')
			if err != nil {
				ch <- nil
				return
			}
			cmd = append(cmd, strings.TrimRight(arg, "\r\n"))
		}
		_, _ = conn.Write([]byte("+OK\r\n"))
		ch <- cmd
	}()
	return l.Addr().String(), ch
}

// This must run before TestAuthWithPassword: setting a flag cannot be undone,
// and flag.Visit only reports flags that were set.
func TestNoAuthWithoutPassword(t *testing.T) {
	if redisPassword() != "" {
		t.Skip("storage_driver_password was already set by an earlier run")
	}
	addr, first := fakeRedis(t, 200*time.Millisecond)
	if err := flag.Set("storage_driver_host", addr); err != nil {
		t.Fatal(err)
	}
	d, err := new()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if cmd := <-first; cmd != nil {
		t.Errorf("sent %v without a password configured, want no command", cmd)
	}
}

func TestAuthWithPassword(t *testing.T) {
	addr, first := fakeRedis(t, 5*time.Second)
	if err := flag.Set("storage_driver_host", addr); err != nil {
		t.Fatal(err)
	}
	if err := flag.Set("storage_driver_password", "s3cret"); err != nil {
		t.Fatal(err)
	}
	d, err := new()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	want := []string{"AUTH", "s3cret"}
	if got := <-first; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("first command = %v, want %v", got, want)
	}
}
