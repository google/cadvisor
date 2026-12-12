---
title: Overview
---

# Monitor container resources

cAdvisor collects CPU, memory, filesystem and network statistics for each container on a Linux host. Run one instance per machine to inspect individual containers or see the totals for the entire host.

<div class="flow" role="group" aria-label="How container statistics reach the web UI, Prometheus and the REST API">
  <div class="host">
    <svg width="68" height="48" viewBox="0 0 68 48" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
      <rect x="4" y="3" width="60" height="17" rx="3"/>
      <rect x="4" y="27" width="60" height="17" rx="3"/>
      <path d="M12 12h20M12 36h20M48 12h3m3 0h3M48 36h3m3 0h3"/>
    </svg>
    Linux host
    <small>Containers and cgroups</small>
  </div>
  <span class="arrow" aria-hidden="true">→</span>
  <div class="collector">
    <svg width="82" height="48" viewBox="0 0 82 48" aria-hidden="true">
      <path fill="#ffce32" d="M2 44V32h12V19h12v8h12V5h12v13h12v10h12v16Z"/>
      <path d="M1 32h13V19h12v8h12V5h12v13h12v10h15" fill="none" stroke="currentColor" stroke-width="2"/>
    </svg>
    cAdvisor
    <small>Collect and aggregate</small>
  </div>
  <svg class="branches" viewBox="0 0 80 120" preserveAspectRatio="none" aria-hidden="true">
    <path d="M0 60H80M0 60C44 60 36 16 80 16M0 60C44 60 36 104 80 104" fill="none" stroke="currentColor" stroke-width="2"/>
  </svg>
  <div class="outputs">
    <a href="{{ '/web.html' | relative_url }}">Web UI <code>/containers/</code></a>
    <a href="{{ '/storage/prometheus.html' | relative_url }}">Prometheus <code>/metrics</code></a>
    <a href="{{ '/api_v2.html' | relative_url }}">REST API <code>/api/v2.0/</code></a>
  </div>
</div>

## Get started

1. **Run cAdvisor.** Follow the [Docker or standalone instructions](running.md) for a single machine. For Kubernetes, use the [DaemonSet manifests](https://github.com/google/cadvisor/tree/master/deploy/kubernetes).
2. **Check the process.** With the default port, the following request should return `ok`.

   ```sh
   curl -fsS http://localhost:8080/healthz
   ```

3. **Inspect a container.** Open `http://localhost:8080/containers/` on the host. Select a container to view its resource usage over time.

> Keep the monitoring endpoints on a trusted network. [Web UI authentication](web.md#web-ui-authentication) covers the container view only. The REST API and Prometheus endpoint need separate access controls.

## Read the metrics

To see the latest CPU usage counters, query the default [Prometheus endpoint](storage/prometheus.md) on the host.

```sh
curl -fsS http://localhost:8080/metrics | grep '^container_cpu_usage_seconds_total{'
```

The counter measures cumulative CPU time in seconds. To see recent usage in Prometheus, use `rate(container_cpu_usage_seconds_total[5m])`.

For a JSON response, request the most recent sample for the root container with the [REST API](api_v2.md#container-stats).

```sh
curl -fsS 'http://localhost:8080/api/v2.0/stats/?count=1'
```
