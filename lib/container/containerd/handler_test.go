// Copyright 2017 Google Inc. All Rights Reserved.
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

// Handler for containerd containers.
package containerd

import (
	"context"
	"errors"
	"testing"

	"github.com/containerd/typeurl/v2"
	specs "github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"

	"github.com/google/cadvisor/lib/container"
	"github.com/google/cadvisor/lib/container/containerd/containers"
	"github.com/google/cadvisor/lib/fs"
	info "github.com/google/cadvisor/lib/model"
)

func init() {
	typeurl.Register(&specs.Spec{}, "types.contianerd.io/opencontainers/runtime-spec", "v1", "Spec")
}

type mockedMachineInfo struct{}

func (m *mockedMachineInfo) GetMachineInfo() (*info.MachineInfo, error) {
	return &info.MachineInfo{}, nil
}

func (m *mockedMachineInfo) GetVersionInfo() (*info.VersionInfo, error) {
	return &info.VersionInfo{}, nil
}

func TestHandler(t *testing.T) {
	as := assert.New(t)
	type testCase struct {
		client               ContainerdClient
		name                 string
		machineInfoFactory   info.MachineInfoFactory
		fsInfo               fs.FsInfo
		cgroupSubsystems     map[string]string
		inHostNamespace      bool
		metadataEnvAllowList []string
		includedMetrics      container.MetricSet

		hasErr         bool
		errContains    string
		checkReference *info.ContainerReference
		checkEnvVars   map[string]string
	}
	testContainers := make(map[string]*containers.Container)
	testContainer := &containers.Container{
		ID:     "40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
		Labels: map[string]string{"io.cri-containerd.kind": "sandbox"},
	}
	spec := &specs.Spec{Root: &specs.Root{Path: "/test/"}, Process: &specs.Process{Env: []string{"TEST_REGION=FRA", "TEST_ZONE=A", "HELLO=WORLD"}}}
	testContainer.Spec, _ = typeurl.MarshalAnyToProto(spec)
	testContainers["40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9"] = testContainer
	for _, ts := range []testCase{
		{
			mockcontainerdClient(nil, nil),
			"/kubepods/pod068e8fa0-9213-11e7-a01f-507b9d4141fa/40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
			nil,
			nil,
			nil,
			false,
			nil,
			nil,
			true,
			"unable to find container \"40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9\"",
			nil,
			nil,
		},
		{
			mockcontainerdClient(testContainers, nil),
			"/kubepods/pod068e8fa0-9213-11e7-a01f-507b9d4141fa/40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
			&mockedMachineInfo{},
			nil,
			nil,
			false,
			nil,
			nil,
			false,
			"",
			&info.ContainerReference{
				Id:        "40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
				Name:      "/kubepods/pod068e8fa0-9213-11e7-a01f-507b9d4141fa/40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
				Aliases:   []string{"40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9", "/kubepods/pod068e8fa0-9213-11e7-a01f-507b9d4141fa/40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9"},
				Namespace: k8sContainerdNamespace,
			},
			map[string]string{},
		},
		{
			mockcontainerdClient(testContainers, nil),
			"/kubepods/pod068e8fa0-9213-11e7-a01f-507b9d4141fa/40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
			&mockedMachineInfo{},
			nil,
			nil,
			false,
			[]string{"TEST"},
			nil,
			false,
			"",
			&info.ContainerReference{
				Id:        "40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
				Name:      "/kubepods/pod068e8fa0-9213-11e7-a01f-507b9d4141fa/40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9",
				Aliases:   []string{"40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9", "/kubepods/pod068e8fa0-9213-11e7-a01f-507b9d4141fa/40af7cdcbe507acad47a5a62025743ad3ddc6ab93b77b21363aa1c1d641047c9"},
				Namespace: k8sContainerdNamespace,
			},
			map[string]string{"TEST_REGION": "FRA", "TEST_ZONE": "A"},
		},
	} {
		handler, err := newContainerdContainerHandler(ts.client, ts.name, ts.machineInfoFactory, ts.fsInfo, ts.cgroupSubsystems, ts.inHostNamespace, ts.metadataEnvAllowList, ts.includedMetrics)
		if ts.hasErr {
			as.NotNil(err)
			if ts.errContains != "" {
				as.Contains(err.Error(), ts.errContains)
			}
		}
		if ts.checkReference != nil {
			cr, err := handler.ContainerReference()
			as.Nil(err)
			as.Equal(*ts.checkReference, cr)
		}
		if ts.checkEnvVars != nil {
			sp, err := handler.GetSpec()
			as.Nil(err)
			as.Equal(ts.checkEnvVars, sp.Envs)
		}
	}
}

// loadErrorClient fails the load of the containers in errs.
type loadErrorClient struct {
	ContainerdClient
	errs map[string]error
}

func (c *loadErrorClient) LoadContainer(ctx context.Context, id string) (*containers.Container, error) {
	if err := c.errs[id]; err != nil {
		return nil, err
	}
	return c.ContainerdClient.LoadContainer(ctx, id)
}

func TestPodNetworkStats(t *testing.T) {
	t.Cleanup(podNetworkReporters.Clear)
	as := assert.New(t)
	cntrs := make(map[string]*containers.Container)
	add := func(id, kind, sandboxID string) {
		spec, err := typeurl.MarshalAnyToProto(&specs.Spec{Process: &specs.Process{}, Annotations: map[string]string{"io.kubernetes.cri.sandbox-id": sandboxID}})
		as.NoError(err)
		cntrs[id] = &containers.Container{ID: id, Labels: map[string]string{"io.cri-containerd.kind": kind}, Spec: spec}
	}
	add("pause", "sandbox", "pause")
	add("with-pause", "container", "pause")
	add("first", "container", "no-container")
	add("second", "container", "no-container")
	add("load-error", "container", "unavailable")
	add("not-cri", "", "no-container")

	client := &loadErrorClient{ContainerdClient: mockcontainerdClient(cntrs, nil), errs: map[string]error{
		"no-container": ErrNotFound,
		"unavailable":  errors.New("unavailable"),
	}}
	metrics := container.MetricSet{container.NetworkUsageMetrics: struct{}{}}
	newHandler := func(id string) *containerdContainerHandler {
		h, err := newContainerdContainerHandler(client, "/kubepods/pod1/"+id, &mockedMachineInfo{}, nil, nil, false, nil, metrics)
		if err != nil {
			t.Fatal(err)
		}
		return h.(*containerdContainerHandler)
	}
	hasNetworkMetrics := func(id string) bool {
		return newHandler(id).includedMetrics.Has(container.NetworkUsageMetrics)
	}
	// keeps returns true if the handler keeps the network stats of a sample
	// that has an interface.
	keeps := func(h *containerdContainerHandler) bool {
		stats := &info.ContainerStats{Network: &info.NetworkStats{Interfaces: []info.InterfaceStats{{Name: "eth0"}}}}
		h.filterPodNetwork(stats)
		return len(stats.Network.Interfaces) == 1
	}

	// A pod with a sandbox container: only the sandbox container reports.
	as.True(hasNetworkMetrics("pause"))
	as.True(keeps(newHandler("pause")))
	as.False(hasNetworkMetrics("with-pause"))
	// The lookup of the sandbox container failed.
	as.False(hasNetworkMetrics("load-error"))
	// The rule is only for CRI containers.
	as.False(hasNetworkMetrics("not-cri"))

	// A pod with no sandbox container: the first container whose stats have
	// an interface reports.
	as.True(hasNetworkMetrics("first"))
	first, second := newHandler("first"), newHandler("second")
	as.True(keeps(first))
	as.False(keeps(second))
	as.True(keeps(first))
	// A sample with no interface, as after the exit of the task.
	first.filterPodNetwork(&info.ContainerStats{Network: &info.NetworkStats{}})
	as.True(keeps(second))
	// The second container gets no stats. A new handler for the first
	// container reports.
	second.filterPodNetwork(nil)
	replacement := newHandler("first")
	as.True(keeps(replacement))
	as.False(keeps(second))
	// Cleanup of the old handler of the same container changes nothing.
	first.Cleanup()
	as.True(keeps(replacement))
	// Cleanup of the handler that reports.
	replacement.Cleanup()
	as.True(keeps(second))

	// The rule needs the interface metrics.
	metrics = container.MetricSet{container.NetworkTcpUsageMetrics: struct{}{}}
	as.Empty(newHandler("first").sandboxID)
}

func TestGetExitCode(t *testing.T) {
	tests := []struct {
		name         string
		exitStatus   uint32
		returnErr    error
		expectErr    bool
		errContains  string
		expectedCode int
	}{
		{
			name:         "successful exit code 0",
			exitStatus:   0,
			returnErr:    nil,
			expectErr:    false,
			expectedCode: 0,
		},
		{
			name:         "successful exit code 1",
			exitStatus:   1,
			returnErr:    nil,
			expectErr:    false,
			expectedCode: 1,
		},
		{
			name:         "task not stopped",
			exitStatus:   0,
			returnErr:    assert.AnError,
			expectErr:    true,
			expectedCode: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			as := assert.New(t)

			mockClient := &containerdClientMock{
				returnErr:  tt.returnErr,
				exitStatus: tt.exitStatus,
			}

			h := &containerdContainerHandler{
				client: mockClient,
				reference: info.ContainerReference{
					Id: "test-container-id",
				},
			}

			code, err := h.GetExitCode()

			if tt.expectErr {
				as.Error(err)
				as.Equal(tt.expectedCode, code)
			} else {
				as.NoError(err)
				as.Equal(tt.expectedCode, code)
			}
		})
	}
}
