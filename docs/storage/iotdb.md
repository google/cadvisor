# Exporting cAdvisor Stats to Apache IoTDB

cAdvisor exposes Prometheus metrics on its default `/metrics` endpoint. Apache IoTDB can ingest
these metrics with the `metric-scrape` service from
[Apache IoTDB Extras](https://github.com/apache/iotdb-extras/tree/v2.0.11/metric-scrape).
Metric Scrape periodically scrapes Prometheus text endpoints and writes samples into the
Apache IoTDB table model.

This integration uses cAdvisor's Prometheus endpoint and does not use the `-storage_driver`
flag.

## Prerequisites

- Apache IoTDB.
- [Apache IoTDB Extras](https://github.com/apache/iotdb-extras) 2.0.11, which includes the
  `metric-scrape` module.
- JDK 17 or newer to run Metric Scrape.

## cAdvisor configuration

No additional flags are required to expose the Prometheus endpoint; it is served at `/metrics`
by default. If `-prometheus_endpoint` is changed, update `metrics_path` in the Metric Scrape
configuration accordingly.

When scraping cAdvisor, disable dynamic container label export to keep the resulting tag
cardinality bounded:

```bash
cadvisor -store_container_labels=false
```

If container labels are needed, select a fixed set with `-whitelisted_container_labels`.

## Metric Scrape configuration

Build the Metric Scrape jar from the Apache IoTDB Extras source tree:

```bash
git clone --depth 1 --branch v2.0.11 https://github.com/apache/iotdb-extras.git
cd iotdb-extras
mvn -B -pl metric-scrape -am -DskipTests clean package
```

The runnable jar is `metric-scrape/target/metric-scrape-2.0.11.jar`.

Run Metric Scrape with a configuration that points at the cAdvisor instance:

```yaml
global:
  scrape_interval: 15s
  scrape_timeout: 10s
  iotdb_database: 'cadvisor'
  iotdb_username: 'root'
  iotdb_password: 'root'
  iotdb_urls: ['iotdb:6667']

scrape_configs:
  - job_name: 'cadvisor'
    metrics_path: /metrics
    static_configs:
      - targets: ['cadvisor:8080']
```

```bash
java -jar metric-scrape/target/metric-scrape-2.0.11.jar -c metric-scrape.yml
```

Add one target per cAdvisor node. Metric Scrape creates one IoTDB table per Prometheus metric
family; sample metric names become `DOUBLE` fields and sample labels, `job_name`, `instance`,
and static labels become `STRING` tags.

Metric Scrape relies on IoTDB automatic schema creation, which is enabled by default
(`enable_auto_create_schema=true`). To bound storage, create the database with a TTL before the
first scrape; tables created later inherit the database TTL:

```sql
CREATE DATABASE IF NOT EXISTS cadvisor WITH (TTL=604800000);
```

## Example query

```sql
USE cadvisor;

SELECT time, job_name, instance, id, name, container_cpu_usage_seconds_total
FROM container_cpu_usage_seconds_total
ORDER BY time DESC
LIMIT 10;
```
