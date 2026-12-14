// Copyright 2025 Google Inc. All Rights Reserved.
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

package metrics

import (
	"sort"
	"testing"

	"github.com/google/cadvisor/lib/container"
	info "github.com/google/cadvisor/lib/model"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPrometheusCollectorCachedDescsKeepExtraLabels guards the per-scrape descs
// against sharing one backing array. When two raw labels collide after
// sanitizing ("foo.bar" and "foo_bar" both become "foo_bar") one is dropped,
// which leaves spare capacity in the base label slice; building every desc
// with append(baseLabels, extraLabels...) would then make them alias each
// other, and the last extra label written would show up on every cached
// desc (container_cpu_usage_seconds_total{interface="cpu00"}).
func TestPrometheusCollectorCachedDescsKeepExtraLabels(t *testing.T) {
	c := NewPrometheusCollector(testSubcontainersInfoProvider{}, func(container *info.ContainerInfo) map[string]string {
		s := DefaultContainerLabels(container)
		s["foo.bar"] = "a"
		s["foo_bar"] = "b"
		return s
	}, container.AllMetrics, now, info.RequestOptions{})
	reg := prometheus.NewRegistry()
	reg.MustRegister(c)

	wantExtra := make(map[string][]string, len(c.containerMetrics))
	for _, cm := range c.containerMetrics {
		wantExtra[cm.name] = cm.extraLabels
	}

	// Scrape twice: the first scrape builds the cache, the second reads it.
	for scrape := 1; scrape <= 2; scrape++ {
		mfs, err := reg.Gather()
		require.NoError(t, err, "scrape %d", scrape)
		checked := 0
		for _, mf := range mfs {
			extra, ok := wantExtra[mf.GetName()]
			if !ok || len(extra) == 0 {
				continue
			}
			for _, m := range mf.GetMetric() {
				names := make(map[string]struct{}, len(m.GetLabel()))
				for _, lp := range m.GetLabel() {
					names[lp.GetName()] = struct{}{}
				}
				_, hasFooBar := names["foo_bar"]
				assert.Truef(t, hasFooBar, "scrape %d: %s lost the collided base label; labels %v", scrape, mf.GetName(), m.GetLabel())
				for _, e := range extra {
					_, has := names[e]
					assert.Truef(t, has, "scrape %d: %s is missing its extra label %q; labels %v", scrape, mf.GetName(), e, m.GetLabel())
				}
				checked++
			}
		}
		require.NotZero(t, checked, "scrape %d emitted no metrics with extra labels", scrape)
	}
}

// TestPrometheusCollectorCollidingLabelsUseThePresentOne covers raw labels
// that sanitize to the same name ("foo.bar" and "foo_bar" both become
// "foo_bar"): each container must report the value of the one it has, and a
// container that has both the first in sorted order.
func TestPrometheusCollectorCollidingLabelsUseThePresentOne(t *testing.T) {
	// Three containers: /docker/...0, ...1 and ...2.
	provider := fanOutInfoProvider{n: 3}
	containers, err := provider.GetRequestedContainersInfo("/", info.RequestOptions{})
	require.NoError(t, err)
	names := make([]string, 0, len(containers))
	for name := range containers {
		names = append(names, name)
	}
	sort.Strings(names)
	onlyDot, onlyUnderscore, both := names[0], names[1], names[2]

	c := NewPrometheusCollector(provider, func(container *info.ContainerInfo) map[string]string {
		s := map[string]string{LabelID: container.Name}
		switch container.Name {
		case onlyDot:
			s["foo.bar"] = "from-dot"
		case onlyUnderscore:
			s["foo_bar"] = "from-underscore"
		case both:
			s["foo.bar"] = "both-dot"
			s["foo_bar"] = "both-underscore"
		}
		return s
	}, container.AllMetrics, now, info.RequestOptions{})
	reg := prometheus.NewRegistry()
	reg.MustRegister(c)

	want := map[string]string{
		onlyDot:        "from-dot",
		onlyUnderscore: "from-underscore",
		both:           "both-dot", // "foo.bar" sorts before "foo_bar"
	}
	// Twice: the result must not depend on map iteration order.
	for scrape := 1; scrape <= 2; scrape++ {
		mfs, err := reg.Gather()
		require.NoError(t, err, "scrape %d", scrape)
		checked := 0
		for _, mf := range mfs {
			if mf.GetName() != "container_last_seen" {
				continue
			}
			for _, m := range mf.GetMetric() {
				labels := map[string]string{}
				for _, lp := range m.GetLabel() {
					labels[lp.GetName()] = lp.GetValue()
				}
				assert.Equalf(t, want[labels[LabelID]], labels["foo_bar"], "scrape %d: container %s", scrape, labels[LabelID])
				checked++
			}
		}
		require.Equal(t, 3, checked, "scrape %d: expected one container_last_seen per container", scrape)
	}
}
