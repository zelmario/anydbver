# anydbver — Deployment Instructions

A practical guide to `anydbver deploy`. This document explains the command
structure, every building block of a node definition, and shows a library
of real, copy-pasteable examples for the most common scenarios.

If you only read one section, read [Command Anatomy](#command-anatomy) and
[Cheatsheet](#cheatsheet).

---

## Table of contents

1. [What anydbver does](#what-anydbver-does)
2. [Command Anatomy](#command-anatomy)
3. [Cheatsheet](#cheatsheet)
4. [Products you can deploy](#products-you-can-deploy)
5. [Specifying versions](#specifying-versions)
6. [Choosing the OS](#choosing-the-os)
7. [Node options reference](#node-options-reference)
8. [Examples by scenario](#examples-by-scenario)
   - [MySQL / Percona Server / MariaDB](#mysql--percona-server--mariadb)
   - [Percona XtraDB Cluster (Galera)](#percona-xtradb-cluster-galera)
   - [MySQL Group Replication + Router](#mysql-group-replication--router)
   - [MySQL with Orchestrator / ProxySQL / Xtrabackup](#mysql-with-orchestrator--proxysql--xtrabackup)
   - [PostgreSQL replication](#postgresql-replication)
   - [PostgreSQL HA with Patroni / repmgr / HAProxy](#postgresql-ha-with-patroni--repmgr--haproxy)
   - [PostgreSQL backups with Barman](#postgresql-backups-with-barman)
   - [MongoDB / PSMDB replica set](#mongodb--psmdb-replica-set)
   - [MongoDB vector search (mongot)](#mongodb-vector-search-mongot)
   - [ClickHouse](#clickhouse-1)
   - [MongoDB sharded cluster](#mongodb-sharded-cluster)
   - [Backups (pgbackrest, PBM, MinIO)](#backups-pgbackrest-pbm-minio)
   - [PMM (monitoring)](#pmm-monitoring)
   - [Coroot (monitoring)](#coroot-monitoring)
   - [Kubernetes operators (k3d)](#kubernetes-operators-k3d)
   - [LDAP / Kerberos authentication](#ldap--kerberos-authentication)
   - [Shared storage with NFS](#shared-storage-with-nfs)
   - [Benchmarking with sysbench](#benchmarking-with-sysbench)
9. [Docker-image mode](#docker-image-mode)
10. [Faster repeat deploys (automatic)](#faster-repeat-deploys-automatic)
11. [Managing the environment](#managing-the-environment)
12. [Injecting network faults (chaos)](#injecting-network-faults-chaos)
13. [Getting help from the CLI](#getting-help-from-the-cli)
14. [Troubleshooting](#troubleshooting)

---

## What anydbver does

`anydbver` spins up multi-node database clusters as Docker containers (or
as nested Docker-in-Docker Kubernetes clusters via k3d). You describe the
topology on a single command line and it runs Ansible inside to install
and configure the software.

It is designed for **short-lived, throwaway** test environments:
reproducing bugs, testing upgrades, trying a new HA topology, etc.

---

## Command Anatomy

Every `anydbver deploy` invocation is a sequence of **node blocks**:

```
anydbver deploy  <node0 block>  node1  <node1 block>  node2  <node2 block>  ...
```

- A **node block** is one or more "things to install on that node",
  separated by spaces.
- Use `nodeN` (literal word, e.g. `node1`, `node2`) to switch the
  following items onto a new node.
- **`node0` is implicit** — whatever comes right after `deploy` applies
  to node0, until the first `nodeN`.

Each "thing to install" has the shape:

```
product:version,option1=value1,option2=value2,flag
```

| Separator | Meaning                               |
|-----------|---------------------------------------|
| `:`       | between the product and its version   |
| `,`       | between the version and options, and between options |
| `=`       | between an option key and its value   |
| space     | moves to the next item on the node, or (when `nodeN` is next) to the next node |

Simplest possible deploy:

```sh
anydbver deploy ps
```

That installs the latest Percona Server for MySQL on node0.

Two nodes with async replication:

```sh
anydbver deploy ps:8.4  node1  ps:8.4,master=node0
```

Reading left to right:
1. On node0: install `ps` (Percona Server), version `8.4`.
2. Switch to `node1`.
3. On node1: install `ps` version `8.4`, with option `master=node0`
   (i.e. be a replica of node0).

---

## Cheatsheet

```sh
# Single node, latest Percona Server
anydbver deploy ps

# Single node, specific PostgreSQL version
anydbver deploy pg:18

# Two nodes — MySQL source + replica
anydbver deploy ps:8.4  node1  ps:8.4,master=node0

# Three-node PXC 8.4 Galera cluster
anydbver deploy pxc:8.4 \
  node1 pxc:8.4,master=node0,galera \
  node2 pxc:8.4,master=node0,galera

# Three-node PSMDB 8.0 replica set
anydbver deploy psmdb:8.0,replica-set=rs0 \
  node1 psmdb:8.0,replica-set=rs0,master=node0 \
  node2 psmdb:8.0,replica-set=rs0,master=node0

# Percona PostgreSQL 17 + Patroni + pgbackrest (two nodes)
anydbver deploy ppg:17 patroni:cluster=cluster1 pgbackrest \
  node1 ppg:17,master=node0 patroni:master=node0,cluster=cluster1 pgbackrest

# PMM 3.7 server + monitored Percona Server node
anydbver deploy pmm:3.7.0,docker-image,port=12443 \
  node1 ps:latest pmm-client:3.7.0-7,server=node0:8443

# PXC operator on k3d
anydbver deploy k3d k8s-pxc:1.17.0

# List running nodes, then destroy everything
anydbver list
anydbver destroy
```

---

## Products you can deploy

You can use the full keyword or any documented **alias**. Ask the CLI for
the authoritative list:

```sh
anydbver deploy help keywords        # all keywords
anydbver deploy help percona-server  # usage + aliases for one keyword
```

### Databases

| Keyword                   | Aliases                      | What it is                                |
|---------------------------|------------------------------|-------------------------------------------|
| `percona-server`          | `ps`, `percona-server-mysql` | Percona Server for MySQL                  |
| `percona-xtradb-cluster`  | `pxc`                        | Percona XtraDB Cluster (Galera)           |
| `mysql`                   |                              | Oracle MySQL Community                    |
| `mariadb`                 |                              | MariaDB                                   |
| `mydb`                    |                              | MySQL-family variant (same options as `mysql`) |
| `postgresql`              | `pg`, `postgres`             | PostgreSQL from PGDG                      |
| `percona-postgresql`      | `ppg`, `percona-postgres`    | Percona Distribution for PostgreSQL       |
| `percona-server-mongodb`  | `psmdb`                      | Percona Server for MongoDB                |
| `mongodb`                 | `mongodb-community`          | MongoDB Community 5.0 to 9.0 (same options as `psmdb`) |
| `percona-search-mongodb`  | `mongot`                     | mongot for vector and full-text search, next to PSMDB 8.3+ |
| `valkey`                  |                              | Valkey (Redis fork)                       |
| `clickhouse`              | `clickhouse-server`          | ClickHouse, with a built-in ClickHouse Keeper for replicas |

### Replication / HA / proxies

| Keyword                  | What it is                                       |
|--------------------------|--------------------------------------------------|
| `patroni`                | PostgreSQL HA (etcd + auto-failover)             |
| `repmgr`                 | PostgreSQL replication manager                   |
| `percona-orchestrator`   | MySQL topology manager                           |
| `percona-proxysql`       | ProxySQL                                         |
| `haproxy-pg`             | HAProxy tuned for PostgreSQL                     |
| `haproxy-patroni`        | HAProxy tuned for Patroni clusters               |
| `haproxy-galera`         | HAProxy for PXC, checks clustercheck on port 9200 (`pxc:...,clustercheck`) |
| `percona-haproxy`        | Use Percona's HAProxy build on the HAProxy node: `percona-haproxy:2.8`, `percona-haproxy:3.4`, `repo=` to pick the repository |
| `pgbouncer`              | PostgreSQL connection pooler                     |

### Backup

| Keyword                  | What it is                                       |
|--------------------------|--------------------------------------------------|
| `pgbackrest`             | PostgreSQL backup tool                           |
| `barman`                 | PostgreSQL backup manager                        |
| `percona-backup-mongodb` (alias `pbm`) | MongoDB backup tool                |
| `percona-xtrabackup` (alias `pxb`) | Hot backup tool for MySQL / Percona Server |

### Monitoring / Observability

| Keyword              | Aliases | What it is                              |
|----------------------|---------|-----------------------------------------|
| `pmm-server`         | `pmm`   | Percona Monitoring and Management server (always a docker-image node, a floating tag like `pmm:3` is pulled) |
| `pmm-client`         |         | Percona Monitoring and Management agent |
| `k8s-pmm`            |         | PMM running inside Kubernetes           |
| `coroot-server`      | `coroot` | Coroot observability server (eBPF + DB metrics) |
| `coroot-client`      | `coroot-agent` | Registers a database with a coroot server |

### Object storage

| Keyword       | What it is                             |
|---------------|----------------------------------------|
| `minio`       | MinIO S3-compatible storage            |
| `k8s-minio`   | MinIO inside Kubernetes                |

### Shared filesystem

| Keyword        | Aliases | What it is                                          |
|----------------|---------|-----------------------------------------------------|
| `nfs-server`   | `nfs`   | NFSv4 server exporting `/srv/nfs` (tmpfs-backed)    |
| `nfs-client`   |         | Mount the export at `/mnt/nfs` (or `mount=/path`)   |

### Auth / directory

| Keyword        | What it is                                 |
|----------------|--------------------------------------------|
| `ldap`         | OpenLDAP server                            |
| `ldap-master`  | Point a client node at an LDAP server      |
| `kerberos`     | Kerberos (Samba-based) KDC                 |

### Kubernetes

| Keyword                          | Aliases             | What it is                           |
|----------------------------------|---------------------|--------------------------------------|
| `k3d`                            |                     | Create a nested k3d cluster          |
| `cert-manager`                   |                     | TLS cert management in k8s           |
| `percona-server-mysql-operator`  | `k8s-ps`, `k8s-mysql` | MySQL operator                     |
| `percona-xtradb-cluster-operator`| `k8s-pxc`           | PXC operator                         |
| `percona-server-mongodb-operator`| `k8s-psmdb`, `k8s-mongo` | PSMDB operator                   |
| `percona-postgresql-operator`    | `k8s-pg`            | PostgreSQL operator                  |
| `cloudnative-pg-operator`        | `k8s-cnpg`, `cnpg`  | CloudNativePG operator               |
| `crunchy-postgres-operator`      | `k8s-crunchy`, `crunchy` | Crunchy Postgres for Kubernetes (PGO) |
| `k8s-pmm`                        |                     | PMM inside k8s                       |
| `k8s-pmm-ha`                     | `pmm-ha`            | PMM HA (Tech Preview) on k8s         |

### Benchmark

| Keyword     | What it is                     |
|-------------|--------------------------------|
| `sysbench`  | Database benchmark driver      |

---

## Specifying versions

Four forms, in order of specificity:

```sh
anydbver deploy ps           # latest supported major (currently 8.4)
anydbver deploy ps:latest    # same as above — explicit
anydbver deploy ps:8.4       # latest 8.4.x
anydbver deploy ps:8.4.5     # exact version
anydbver deploy ps:8.0       # latest 8.0.x (previous LTS)
```

- The mapping from short version → concrete package version lives in
  `anydbver_version.sql` (compiled into `~/.config/anydbver/anydbver_version.db`).
- Run `anydbver update` to refresh the local version DB from GitHub master.
- For PMM client specifically, the version also carries a release suffix:
  `pmm-client:3.7.0-7`.

When you want an unmodified upstream container instead of package-based
install, use [docker-image mode](#docker-image-mode).

---

## Choosing the OS

Add `os:<name>` as a node item to change the base OS for that node:

```sh
anydbver deploy os:el8 ps         # Percona Server (latest) on Rocky Linux 8
anydbver deploy os:el9 pg:18      # PostgreSQL 18 on Rocky Linux 9
anydbver deploy os:el10 pg:18     # PostgreSQL 18 on Rocky Linux 10
anydbver deploy os:jammy kerberos # Kerberos KDC on Ubuntu Jammy
anydbver deploy os:el8 ppg:17     # Percona PG 17 on Rocky Linux 8
```

Common OS keywords: `el7`, `el8`, `el9`, `el10` (RHEL/Rocky family),
`jammy`, `focal`, `noble` (Ubuntu), `bookworm` (Debian),
`sles15` (SUSE Linux Enterprise Server 15 SP7). The menu per-node is
driven by `anydbver_version.sql`.

**SUSE is a bare-OS platform only.** `os:sles15` (aliases `sles`, `suse`,
`suse15`) gives a real SLES 15 SP7 node built from the freely
redistributable SLE BCI base image — systemd, sshd and a working `zypper`,
with no SUSE subscription required. No database or tool can be installed on
it yet, because no vendor publishes zypper repositories anydbver can consume,
so the version database has no `sles15` rows. Asking for software on a SUSE
node fails immediately with an explanatory message rather than part way
through a role. Use it to reproduce SLE-specific behaviour by hand:

```sh
anydbver deploy node0 os:sles15
anydbver exec node0 -- zypper -n install <whatever you are testing>
```

---

## Node options reference

Options are passed as `,key=value` or as bare flags after the version.
The same key often means different things per product — the CLI help is
the authoritative source (`anydbver deploy help <keyword>`). These are
the ones you will use most often.

> The authoritative list of options for every product is printed by
> `anydbver deploy help <keyword>` — consult it when an option below
> isn't enough. The tables in this section only list options that have
> a **documented real example** in the CLI or README.

### Topology (MySQL / Percona Server / MariaDB / PXC)

| Option              | Meaning                                             |
|---------------------|-----------------------------------------------------|
| `master=nodeN`      | Configure as replica of `nodeN`                     |
| `master=default`    | Replica of node0                                    |
| `group-replication` | Join MySQL Group Replication (InnoDB Cluster)       |
| `galera`            | Join Galera cluster (PXC, MariaDB)                  |
| `mysql-router`      | Install MySQL Router on this node                   |
| `nogtid`            | Async replication **without** GTIDs                 |
| `expose=3306`       | Publish the port to the host                        |
| `rocksdb`           | Enable RocksDB storage engine (ps)                  |
| `sql=URL`           | Load a SQL file from S3, `https://KEY:SECRET@host:port/bucket/file.sql` (ps, mysql, pxc, pg, ppg) |

### Topology (PostgreSQL)

| Option              | Meaning                                             |
|---------------------|-----------------------------------------------------|
| `master=nodeN`      | Streaming replica of `nodeN`                        |
| `primary=nodeN`     | Same as `master=` in PG (either form works)         |
| `wal=logical`       | Enable logical replication slot                     |
| `cluster=name`      | Patroni cluster name                                |
| `standby=nodeN`     | Patroni standby cluster pointing at another cluster |
| `etcd-ip=nodeN`     | Use `nodeN` as etcd endpoint                        |
| `clustercheck`      | Enable HAProxy-compatible health endpoint           |
| `tde`               | pg_tde with a local key file (ppg 17+, EL, no `master=`) |
| `tde=vault`         | pg_tde with HashiCorp Vault on the same node        |
| `tde-wal`           | Also encrypt WAL (`pg_tde.wal_encrypt = on`)        |

### Topology (MongoDB / PSMDB)

| Option                | Meaning                                             |
|-----------------------|-----------------------------------------------------|
| `replica-set=rs0`     | Join replica set `rs0`                              |
| `master=nodeN`        | Follow the primary on `nodeN`                       |
| `role=shard` / `shardsrv` | Run this mongod as a shard member               |
| `role=cfg` / `configsrv`  | Run this mongod as a config server              |
| `mongos-cfg:name/n0,n1,n2`            | mongos: config-server RS definition |
| `mongos-shard:rs0/n0,n1,n2,rs1/...`   | mongos: shard RS list               |

Add the separate `mongot` keyword to a `psmdb:8.3,replica-set=...` node for
vector and full-text search, see
[MongoDB vector search (mongot)](#mongodb-vector-search-mongot).

### Backup

| Option                | Meaning                                             |
|-----------------------|-----------------------------------------------------|
| `s3=nodeN/path`       | Use MinIO on `nodeN`, bucket path                   |
| `source=nodeN`        | Barman backup source                                |
| `method=rsync` / `method=streaming-only` | Barman backup method             |

### Container / image

| Option                                       | Meaning                              |
|----------------------------------------------|--------------------------------------|
| `docker-image`                               | Use an unmodified upstream image     |
| `docker-image=registry/image:tag`            | Use a specific image and tag         |
| `expose=<port>`                              | Publish port to the host             |
| `admin-port=9091:9090`                       | Explicit host:container port map     |
| `cpus=2`                                     | CPU limit for the container (default `--cpus`) |
| `cpuset=0-3`                                 | Pin the container to these cores; also shrinks Go thread pools (PMM) |

### Authentication

| Option                     | Meaning                                         |
|----------------------------|-------------------------------------------------|
| `ldap-master=default`      | Bind to the `ldap` server on node0              |
| `kerberos-server=nodeN`    | Use `nodeN` as the KDC (for PSMDB GSSAPI, etc.) |

### Kubernetes (k3d, operators)

| Option                  | Meaning                                            |
|-------------------------|----------------------------------------------------|
| `nodes=3`               | Number of k3d nodes                                |
| `cpus=2`                | CPU limit per k3d node container (k3d, default `--cpus`), or per PMM pod (k8s-pmm, which also caps nginx workers) |
| `ingress=443`           | Ingress host port                                  |
| `ingress-type=nginxinc` | Ingress controller flavor                          |
| `host-alias="IP:h1\|h2"`| Extra /etc/hosts entries                           |
| `namespace=db1`         | k8s namespace to deploy into                       |
| `replicas=N`            | Operator replica count (below 3 sets the operator's unsafe flags on k8s-pxc and k8s-ps) |
| `shards=N`              | Operator shard count                               |
| `cluster-name=db1`      | Logical cluster name created by the operator       |
| `db-version=13`         | DB version the operator should provision (a bare version like `8.0.46-38.1` becomes the image tag on k8s-pxc and k8s-psmdb) |
| `storage=2Gi`           | PVC size per instance (k8s-cnpg, k8s-crunchy)      |
| `expose`                | Reach the cluster from outside k8s: LoadBalancer on the PG primary, NodePorts for the rest and for PXC/PSMDB pods (k8s-pg, k8s-crunchy, k8s-pxc, k8s-psmdb) |
| `bucket=name`           | Backup S3 bucket (k8s-pg, k8s-crunchy, k8s-pxc, k8s-psmdb; default the `s3=` path, else `operator-testing`) |
| `s3=URL`                | External S3 backup target, `https://KEY:SECRET@host:port/bucket` (k8s-pg, k8s-crunchy, k8s-pxc, k8s-psmdb; pgBackRest needs https) |
| `region=eu-west-1`      | S3 region (default `us-east-1`)                    |
| `memory=1Gi`            | Memory request/limit per instance                  |
| `sql=path.sql`          | SQL file loaded into the new cluster (k8s-cnpg, k8s-crunchy) |
| `helm`                  | Install the operator via Helm                      |
| `standby`               | Create a standby cluster (k8s-pg)                  |
| `proxysql`              | Enable ProxySQL in the cluster (k8s-pxc)           |
| `certs=self-signed`     | Use self-signed TLS certificates (k8s-minio)       |
| `size=small\|full`       | PMM HA profile (k8s-pmm-ha): small fits one k3d node |
| `password=...`          | PMM admin password (k8s-pmm-ha, default `admin`)   |
| `deps=1.0.0`            | pmm-ha-dependencies chart version (k8s-pmm-ha)     |
| `values=path.yaml`      | Extra helm values file (k8s-pmm-ha, k8s-pg, ...)   |

### Valkey

| Option      | Meaning                                                     |
|-------------|-------------------------------------------------------------|
| `master=nodeN` | Replicate from `nodeN`                                   |
| `sentinel`  | Run Valkey Sentinel on this node                            |
| `cluster=name` | Valkey cluster name                                      |

### ClickHouse

| Option         | Meaning                                                  |
|----------------|----------------------------------------------------------|
| `master=nodeN` | Join the cluster rooted at `nodeN` (3-member Keeper with 3+ nodes) |
| `cluster=name` | Cluster name for `ON CLUSTER` queries (default `cluster1`) |
| `shard=N`      | Shard number of this node (default `1`, all nodes are replicas) |
| `user=name`    | Extra admin user. Without it, the built-in `default` user gets the password. Do not pass `user=default`, anydbver rewrites that value to node0's IP. |
| `password=...` | Admin password (default `verysecretpassword1^`)          |

### sysbench

| Option                | Meaning                                             |
|-----------------------|-----------------------------------------------------|
| `mysql=nodeN`         | Target MySQL node                                   |
| `port=6446`           | Target port (e.g. MySQL Router RW port)             |
| `oltprw`              | Run the OLTP read/write workload                    |

---

## Examples by scenario

Every command below is a real, documented example — either verbatim from
`anydbver deploy help <keyword>`, or from `README.md` / `MONGO.md` /
`CACHING.md`. Before running another one, tear down the previous
environment with `anydbver destroy` (or pass `--keep` to add to the
existing one).

### MySQL / Percona Server / MariaDB

```sh
# Standalone
anydbver deploy ps              # latest (Percona Server 8.4)
anydbver deploy ps:8.4          # latest 8.4.x
anydbver deploy ps:8.4.5        # exact version
anydbver deploy mysql:8.4       # Oracle MySQL 8.4 LTS
anydbver deploy mariadb:11.4    # MariaDB 11.4 LTS

# Async replication (source + replica) — Percona Server 8.4
anydbver deploy ps:8.4  node1 ps:8.4,master=node0

# Same pattern for Oracle MySQL, explicit OS
anydbver deploy mysql:8.4 os:el9  node1 mysql:8.4,master=node0 os:el9

# Async replication without GTID
anydbver deploy ps:8.4,nogtid  node1 ps:8.4,nogtid,master=node0

# Expose MySQL on the host (port 3306)
anydbver deploy ps:latest,expose=3306
```

### Percona XtraDB Cluster (Galera)

```sh
# 3-node PXC 8.4
anydbver deploy pxc:8.4 \
  node1 pxc:8.4,master=node0,galera \
  node2 pxc:8.4,master=node0,galera

# 3-node PXC 8.0 — galera members chained via node1
anydbver deploy pxc:8.0 \
  node1 pxc:8.0,master=node0 \
  node2 pxc:8.0,master=node1,galera \
  node3 pxc:8.0,master=node1,galera

# 3-node MariaDB Galera
anydbver deploy mariadb:11.4,galera \
  node1 mariadb:11.4,master=node0,galera \
  node2 mariadb:11.4,master=node0,galera
```

### MySQL Group Replication + Router

```sh
anydbver deploy \
  node0 ps:8.4,group-replication \
  node1 ps:8.4,group-replication,master=node0 \
  node2 ps:8.4,mysql-router,master=node0
```

### MySQL with Orchestrator / ProxySQL / Xtrabackup

```sh
# ProxySQL in front of a source+replica pair
anydbver deploy ps:8.4  node1 ps:8.4,master=node0  node2 percona-proxysql:latest,master=node0

# MySQL Orchestrator watching a 3-node chain
anydbver deploy \
  ps:8.4 \
  node1 ps:8.4,master=node0 \
  node2 ps:8.4,master=node1 \
  node3 percona-orchestrator:latest,master=node0

# Load a SQL dump into a fresh PS 8.0 and install xtrabackup 8.0
# (PS 8.0 + PXB 8.0 are paired — PXB 8.0 backs up PS 8.0)
anydbver deploy \
  ps:8.0,rocksdb,sql=http://user:pass@172.17.0.1:9000/sampledb/world.sql \
  percona-xtrabackup:8.0
```

### PostgreSQL replication

```sh
# Streaming replication (PostgreSQL 18)
anydbver deploy node0 pg:18,wal=logical \
  node1 pg:18,primary=node0,wal=logical

# PostgreSQL 18 + repmgr (3 nodes)
anydbver deploy pg:18 repmgr \
  node1 pg:18,master=node0 repmgr \
  node2 pg:18,master=node0 repmgr
```

### PostgreSQL HA with Patroni / repmgr / HAProxy

```sh
# Basic 3-node Patroni on vanilla PG
anydbver deploy pg patroni \
  node1 pg:master=node0 patroni:master=node0 \
  node2 pg:master=node0 patroni:master=node0

# HAProxy-PG load balancer in front of a clustercheck-enabled chain
anydbver deploy haproxy-pg:node1,node2,node3 \
  node1 pg:clustercheck \
  node2 pg:master=node1,clustercheck \
  node3 pg:master=node1,clustercheck

# The same with Percona's HAProxy 2.8 build instead of the OS package
anydbver deploy haproxy-pg:node1,node2,node3 percona-haproxy:2.8 \
  node1 pg:clustercheck \
  node2 pg:master=node1,clustercheck \
  node3 pg:master=node1,clustercheck

# HAProxy 3.4 in front of a 3-node PXC 8.0 cluster
anydbver deploy haproxy-galera:node1,node2,node3 percona-haproxy:3.4 \
  node1 pxc:8.0,clustercheck \
  node2 pxc:8.0,master=node1,galera,clustercheck \
  node3 pxc:8.0,master=node1,galera,clustercheck

# pgbouncer in front of a primary + 2 replicas
anydbver deploy pgbouncer:node1,node2,node3 \
  node1 pg \
  node2 pg:master=node1 \
  node3 pg:master=node1

# Full stack: Percona PG 17 + Patroni + pgbackrest (3 nodes) + HAProxy + pgbouncer
anydbver deploy \
  ppg:17 patroni:cluster=cluster1 pgbackrest \
  node1 ppg:17,master=node0 patroni:master=node0,cluster=cluster1 pgbackrest \
  node2 ppg:17,master=node0 patroni:master=node0,cluster=cluster1 pgbackrest \
  node3 haproxy-patroni:node0,node1,node2 \
  node4 pgbouncer:node3

# Primary Patroni cluster + a standby Patroni cluster (Percona PG 17)
anydbver deploy \
  ppg:17 patroni:cluster=cluster11 \
  node1 ppg:17,master=node0 patroni:master=node0,cluster=cluster11 \
  node2 ppg:17,master=node0 patroni:master=node0,cluster=cluster11 \
  node3 ppg:17 patroni:standby=node0,cluster=cluster12 \
  node4 ppg:17,master=node3 patroni:master=node3,cluster=cluster12
```

### PostgreSQL Transparent Data Encryption (pg_tde)

Percona PostgreSQL 17 and later ship pg_tde. The `tde` option installs it,
preloads it, creates the extension in `postgres` and `template1`, and sets a
default principal key named `anydbver-key`:

```sh
# Key in a local keyring file
anydbver deploy ppg:18,tde

# Key in HashiCorp Vault on the same node, WAL encrypted too
anydbver deploy ppg:18,tde=vault,tde-wal os:el9
```

Tables are encrypted when you ask for the `tde_heap` access method:

```sh
anydbver exec node0 -- sudo -u postgres psql -c "create table t (id int) using tde_heap"
anydbver exec node0 -- sudo -u postgres psql -c "select pg_tde_is_encrypted('t')"
```

Vault listens on `127.0.0.1:8200` without TLS, stores its unseal key in
`/etc/vault.d/init.json` and unseals itself when it restarts. That is fine for
a test node and wrong for anything else. Replicas (`master=`) are not
supported with `tde` yet.

### PostgreSQL backups with Barman

Barman is a pull-style backup manager for PostgreSQL. It lives on its own
node and reads from the PG source you point it at.

```sh
# Default Barman topology: rsync/pg_basebackup from node0
anydbver deploy pg  node1 barman:source=node0

# Streaming-only (continuous WAL streaming, no rsync)
anydbver deploy pg  node1 barman:source=node0,method=streaming-only pg
```

### MongoDB / PSMDB replica set

```sh
# Single PSMDB + Percona Backup for MongoDB (no replica set)
anydbver deploy node0 psmdb pbm

# 3-node PSMDB 8.0 replica set backed up to a MinIO on node0
anydbver deploy minio:docker-image \
  node1 psmdb:8.0,replica-set=rs0                    pbm:latest,s3=node0/backup \
  node2 psmdb:8.0,replica-set=rs0,master=node1       pbm:latest,s3=node0/backup \
  node3 psmdb:8.0,replica-set=rs0,master=node1       pbm:latest,s3=node0/backup

# PSMDB 8.0 authenticating against an LDAP server on node0
anydbver deploy ldap node1 ldap-master:default psmdb:8.0
```

### MongoDB vector search (mongot)

`mongot` (alias of `percona-search-mongodb`) installs Percona Search for
MongoDB on the same node as mongod, so `$vectorSearch`, `$search` and
`createSearchIndex()` work right after the deploy. It needs PSMDB 8.3 or
later in a replica set, on el8 or el9 (x86_64 or aarch64). A bare `mongot`
deploys the newest 1.70 build.

```sh
# Single-member replica set with mongot
anydbver deploy node0 os:el9 psmdb:8.3,replica-set=rs0 mongot

# 3-node replica set, one mongot per member
anydbver deploy \
  node0 os:el9 psmdb:8.3,replica-set=rs0 mongot \
  node1 os:el9 psmdb:8.3,replica-set=rs0,master=node0 mongot \
  node2 os:el9 psmdb:8.3,replica-set=rs0,master=node0 mongot
```

anydbver adds the `mongotHost` and `searchIndexManagementHostAndPort`
parameters to `/etc/mongod.conf`, creates the `mongot` user with the
`searchCoordinator` role (password = the `password=` of psmdb), writes
`/etc/mongot/mongot.yml` and waits until `curl localhost:8080/health`
reports `SERVING`. Sharded clusters are not wired yet.

### ClickHouse

Packages come from the official repository at packages.clickhouse.com, for
EL 8/9/10, Ubuntu jammy/noble and Debian bookworm, x86_64 and aarch64. The
version database covers the LTS series from 25.3 and the regular series from
26.4. List them with `anydbver versions clickhouse`.

Choose the version the same way as for the other databases. A series picks
its newest patch, a full version pins it, and no version deploys the newest
LTS (26.8):

```sh
anydbver versions clickhouse                 # every version, newest first
anydbver deploy clickhouse                   # 26.8 LTS, newest patch
anydbver deploy clickhouse:25.3 os:el8       # oldest series, newest 25.3 patch
anydbver deploy clickhouse:26.9.20.23        # exactly this build
```

The series in the version database: 25.3, 25.8, 26.3 and 26.8 (LTS) and
26.4 to 26.10. With `docker-image`, the version is the
`clickhouse/clickhouse-server` image tag.

A node without `master=` is the root of a cluster, and nodes with
`master=nodeN` join it. Every node lists all members in `remote_servers`
(`cluster1` by default) with `internal_replication` on, so `ON CLUSTER` DDL,
`ReplicatedMergeTree` and `Distributed` tables work right after the deploy.
With three or more nodes, the root and the next two nodes run a 3-member
ClickHouse Keeper, so the cluster keeps replicating when one of them stops.
With one or two nodes, the root runs a single Keeper. (Since v0.1.49. In
v0.1.48 a `Distributed` table over `ReplicatedMergeTree` stored every row once
per replica, and node0 held the only Keeper.)

```sh
# Standalone ClickHouse 26.8 LTS on Rocky Linux 9
anydbver deploy clickhouse:26.8 os:el9

# Three replicas, Keeper on node0, node1 and node2
anydbver deploy clickhouse:26.8 \
  node1 clickhouse:26.8,master=node0 \
  node2 clickhouse:26.8,master=node0

# Two shards with two replicas each
anydbver deploy clickhouse:26.8 \
  node1 clickhouse:26.8,master=node0 \
  node2 clickhouse:26.8,master=node0,shard=2 \
  node3 clickhouse:26.8,master=node0,shard=2
```

`clickhouse-client` on each node is already logged in as the admin user:

```sh
echo 'clickhouse-client -q "select * from system.clusters"' | anydbver exec node0
```

### MongoDB sharded cluster

A full sharded cluster needs shards (each a replica set), config servers
(replica set), and one or more `mongos` routers. Same shape as the
`anydbver deploy help percona-server-mongodb` 2-shard example, with the
version bumped to PSMDB 8.0:

```sh
anydbver deploy \
  psmdb:8.0,replica-set=rs0,role=shard \
  node1 psmdb:8.0,replica-set=rs0,role=shard,master=node0 \
  node2 psmdb:8.0,replica-set=rs0,role=shard,master=node0 \
  node3 psmdb:8.0,replica-set=rs1,role=shard \
  node4 psmdb:8.0,replica-set=rs1,role=shard,master=node3 \
  node5 psmdb:8.0,replica-set=rs1,role=shard,master=node3 \
  node6 psmdb:8.0,replica-set=cfg0,role=cfg \
  node7 psmdb:8.0,replica-set=cfg0,role=cfg,master=node6 \
  node8 psmdb:8.0,replica-set=cfg0,role=cfg,master=node6 \
  node9 psmdb:8.0 \
        mongos-cfg:cfg0/node6,node7,node8 \
        mongos-shard:rs0/node0,node1,node2,rs1/node3,node4,node5
```

The same layout with `psmdb:latest` and PBM on every node is also a
documented example — see the `pbm`-augmented 9-node command in
`anydbver deploy help percona-server-mongodb`. See `MONGO.md` for a
3-shard variant.

### Backups (pgbackrest, PBM, MinIO)

```sh
# PostgreSQL 18 backed up to MinIO via pgbackrest
anydbver deploy minio:docker-image  node1 pg:18 pgbackrest:s3=node0

# PSMDB 8.0 replica set backed up via PBM to MinIO
anydbver deploy \
  minio:docker-image \
  node1 psmdb:8.0,replica-set=rs0                    pbm:latest,s3=node0/backup \
  node2 psmdb:8.0,replica-set=rs0,master=node1       pbm:latest,s3=node0/backup
```

### PMM (monitoring)

```sh
# PMM 3.7 server + 3-node group-replication cluster with PMM client
anydbver deploy pmm:3.7.0,docker-image,port=12443 \
  node1 ps:latest,group-replication pmm-client:3.7.0-7,server=node0:8443 \
  node2 ps:latest,group-replication,master=node1 pmm-client:3.7.0-7,server=node0:8443 \
  node3 ps:latest,group-replication,master=node1 pmm-client:3.7.0-7,server=node0:8443

# Minimal PMM 3.7: server + one monitored node
anydbver deploy pmm:3.7.0,docker-image,port=12443 \
  node1 ps:latest pmm-client:3.7.0-7,server=node0:8443

# PMM 2.x is still supported for legacy deployments (port 443 inside)
anydbver deploy pmm:2.42.0,docker-image,port=12443 \
  node1 ps:latest pmm-client:2.42.0-6,server=node0

# PMM using dev/nightly images
anydbver deploy \
  pmm:docker-image=perconalab/pmm-server:dev-latest,port=12443 \
  node1 mysql:latest,docker-image \
  node2 pmm-client:docker-image=perconalab/pmm-client:dev-latest,server=node0,mysql=node1
```

- PMM 2.x listens on port **443** inside the container — `server=node0`
  is enough.
- PMM 3.x listens on **8443** (HTTPS) / **8080** (HTTP) inside the
  container — the client needs `server=node0:8443`.
- In both cases, pick the **host** port for the UI with `port=12443`
  (or any free port).

### Coroot (monitoring)

[Coroot](https://coroot.com/) is an open-source alternative to PMM. Its
cluster-agent scrapes per-database metrics, and its node-agent maps traffic
between nodes with eBPF.

Two keywords, mirroring `pmm` / `pmm-client`: `coroot` on one node for the
server, `coroot-client:server=<node>` next to each database you want watched.

#### MongoDB / PSMDB

```sh
# Three-node replica set
anydbver deploy node0 coroot \
  node1 psmdb:latest,replica-set=rs0 coroot-client:server=node0 \
  node2 psmdb:latest,replica-set=rs0,master=node1 coroot-client:server=node0 \
  node3 psmdb:latest,replica-set=rs0,master=node1 coroot-client:server=node0

# Single node, UI on a fixed port
anydbver deploy node0 coroot:port=9080 \
  node1 psmdb:8.0 coroot-client:server=node0
```

You get replica set roles (`mongo_rs_status`), oplog window, connection
counts, op latencies and WiredTiger cache metrics.

#### PostgreSQL / Percona PG

```sh
# Primary and replica
anydbver deploy node0 coroot:port=9080 \
  node1 ppg:17 coroot-client:server=node0 \
  node2 ppg:17,master=node1 coroot-client:server=node0

# Vanilla PostgreSQL
anydbver deploy node0 coroot \
  node1 pg:16 coroot-client:server=node0
```

On PostgreSQL, `coroot-client` also enables `pg_stat_statements`, so you get
per-query statistics (`pg_top_query_calls_per_second` and friends) on top of
replication, bloat, checkpoint and WAL metrics.

#### MySQL / Percona Server / PXC / MariaDB

```sh
# Percona Server
anydbver deploy node0 coroot:port=9080 \
  node1 ps:latest coroot-client:server=node0

# Three-node PXC cluster, every node monitored
anydbver deploy node0 coroot \
  node1 pxc:8.0 coroot-client:server=node0 \
  node2 pxc:8.0,master=node1 coroot-client:server=node0 \
  node3 pxc:8.0,master=node1 coroot-client:server=node0
```

#### Valkey / Redis

```sh
anydbver deploy node0 coroot \
  node1 valkey:latest,docker-image coroot-client:server=node0
```

#### Databases from plain docker images

`coroot-client` works next to a `docker-image` database too:

```sh
anydbver deploy node0 coroot:port=9080 \
  node1 mysql:latest,docker-image coroot-client:server=node0 \
  node2 postgresql:16,docker-image coroot-client:server=node0
```

#### Several databases at once, and next to PMM

```sh
# One coroot watching three different engines
anydbver deploy node0 coroot:port=9080 \
  node1 ppg:17 coroot-client:server=node0 \
  node2 ps:latest coroot-client:server=node0 \
  node3 valkey:latest,docker-image coroot-client:server=node0

# PMM and coroot side by side on the same database, to compare them
anydbver deploy node0 pmm:3.7.0,docker-image,port=12443 \
  node1 coroot:port=9080 \
  node2 ps:latest pmm-client:3.7.0-7,server=node0:8443 coroot-client:server=node1
```

#### Adding a database to a running coroot

`--keep` reuses what is already there, so you do not rebuild the environment:

```sh
anydbver deploy --keep node0 coroot:port=9080 \
  node1 ppg:17 coroot-client:server=node0 \
  node2 valkey:latest,docker-image coroot-client:server=node0
```

#### Notes

- `coroot` selects docker-image mode on its own, you do not write
  `docker-image`. It brings up five containers: the UI, Prometheus,
  ClickHouse, a cluster-agent and a node-agent. `anydbver destroy` removes
  all of them.
- The UI is published on a random host port unless you pass `port=`. The
  deploy prints the URL. Log in with `admin` / `admin`.
- `coroot-client` installs nothing on the database node. It reads the type
  and credentials from the database keyword next to it and registers that
  node with the coroot server over the API, after the playbook has finished.
  Override with `user=`, `password=` or `port=` when the database is not
  using anydbver defaults:

  ```sh
  anydbver deploy node0 coroot \
    node1 ps:latest coroot-client:server=node0,user=monitor,password=secret
  ```

- Registration takes a minute or two after the databases are up: coroot has
  to see the container before anything can be configured on it. The deploy
  prints what it is waiting for.
- The `pg_stat_statements` setup appends to whatever is already preloaded
  (`repmgr`, `pg_stat_monitor`) rather than replacing it, restarts the server
  once, and skips standbys. A PostgreSQL node from a plain docker image has
  no systemd, so it is skipped there and the query views stay empty.

- **A database takes a couple of minutes to appear in coroot's application
  list.** Coroot hides applications it considers standalone, meaning it has
  seen no traffic between them and anything else, so a database only shows up
  once coroot has linked it to the cluster-agent that scrapes it. anydbver
  restarts the node-agent after the cluster-agent starts scraping so that link
  gets recorded, but coroot still needs a few refresh cycles afterwards. The
  direct links the deploy prints work immediately.

**Docker Desktop and WSL2 limitation.** The coroot node-agent only tracks
containers and processes that already existed when it started, so anydbver
starts it after the databases are up. Resource metrics, the node inventory,
the connection map between database nodes and all the cluster-agent database
metrics work. What does not work there is eBPF query capture for clients you
start afterwards, because the agent cannot resolve their process ids. On
native Linux Docker the agent sees them normally.

This is also why the deploy restarts the node-agent twice: the first time so
it sees the database containers, the second once the cluster-agent is
scraping them, so that connection is in place when the agent scans and coroot
can link the two.

### Kubernetes operators (k3d)

```sh
# Percona XtraDB Cluster operator 1.17
anydbver deploy k3d k8s-pxc:1.17.0

# PXC operator on a cluster that also has MinIO for backups
anydbver deploy k8s-minio k8s-pxc:1.17.0

# MySQL operator 0.10
anydbver deploy k3d k8s-ps:0.10.0

# Percona PostgreSQL operator 2.7
anydbver deploy k3d cert-manager:1.14.2 k8s-pg:2.7.0

# PG operator with a primary cluster + standby cluster in another namespace
anydbver deploy k3d k8s-minio:latest,certs=self-signed cert-manager \
  k8s-pg:2.7.0 \
  k8s-pg:2.7.0,namespace=pgo1,standby

# PG operator installed via Helm
anydbver deploy k3d:v1.25.16-k3s4 \
  cert-manager:1.14.2 \
  k8s-pg:2.7.0,cluster-name=db1,helm

# PG operator pinned to DB major version 16
anydbver deploy k8s-pg:2.7.0,db-version=16

# A major takes the postgres, pgBackRest and pgBouncer images the operator
# release was tested with (e2e-tests/release_versions), so backups work.
# An exact tag (2.8.0+) uses that postgres image and keeps the operator's pgBackRest.
anydbver deploy k3d k8s-pg:2.8.2,db-version=15
anydbver deploy k3d k8s-pg:2.8.2,db-version=15.15-2

# CloudNativePG operator 1.30 (3 instance cluster, PG 18)
anydbver deploy k3d k8s-cnpg:1.30.0

# CloudNativePG: single instance, PostgreSQL 17, bigger volume
anydbver deploy k3d k8s-cnpg:1.30.0,replicas=1,db-version=17,storage=5Gi

# Two CloudNativePG clusters in separate namespaces (one shared operator)
anydbver deploy k3d k8s-cnpg:1.30.0 k8s-cnpg:1.30.0,cluster-name=db1,namespace=pg1

# Crunchy Postgres for Kubernetes (PGO) 5.8.8, 3 instance cluster
anydbver deploy k3d k8s-crunchy:5.8.8

# Crunchy: single instance, PostgreSQL 17, bigger volumes
anydbver deploy k3d k8s-crunchy:5.8.8,replicas=1,db-version=17,storage=5Gi

# Crunchy PGO 6.0 in its own namespace
anydbver deploy k3d k8s-crunchy:6.0.2,cluster-name=db1,namespace=pg1

# Crunchy with pgBackRest backups going to MinIO over HTTPS
anydbver deploy k3d k8s-minio:latest,certs=self-signed cert-manager k8s-crunchy:5.8.8,replicas=1

# Crunchy reachable from the host, backups in a real S3 bucket
anydbver deploy k3d k8s-crunchy:5.8.8,replicas=1,expose,s3=https://KEY:SECRET@s3.eu-west-1.amazonaws.com/my-backups,region=eu-west-1

# PSMDB operator 1.20 with custom cluster domain
anydbver deploy \
  k3d:v1.25.16-k3s4 \
  cert-manager:1.14.2 \
  k8s-psmdb:1.20.1,replicas=1,shards=0,namespace=db1

# Multiple PSMDB namespaces behind one ingress
anydbver deploy \
  k3d:latest,ingress=443,ingress-type=nginxinc,nodes=3,host-alias="172.17.0.1:r1.percona.local|r2.percona.local|r3.percona.local" \
  cert-manager \
  k8s-psmdb:1.20.1,replicas=1,shards=0,namespace=db1 \
  k8s-psmdb:1.20.1,replicas=1,shards=0,namespace=db2 \
  k8s-psmdb:1.20.1,replicas=1,shards=0,namespace=db3
```

To drive kubectl/helm yourself against the created cluster:

```sh
anydbver shell    # enters a container with kubectl + helm wired up
```

Notes on **CloudNativePG** (`k8s-cnpg`), which differs slightly from the Percona
operators:

- The operator always lives in the `cnpg-system` namespace and watches every
  namespace, so `namespace=` picks where the *Cluster* goes, not the operator.
  Deploying several `k8s-cnpg` keywords reuses that single operator.
- `replicas=N` is the total number of instances (1 primary + N-1 replicas), so
  `replicas=1` gives a single node cluster.
- `db-version=17` selects `ghcr.io/cloudnative-pg/postgresql:17`; pass a full
  image reference to use your own build. Without it you get the operator's
  default PostgreSQL version.
- Superuser access is enabled, so `psql -U postgres` works inside the pods. The
  passwords are in the `<cluster-name>-app` and `<cluster-name>-superuser`
  secrets, and the endpoints are `<cluster-name>-rw` / `-ro` / `-r`.
- No cert-manager is needed, and PMM / MinIO backup integration is not wired up
  for CloudNativePG yet.

Notes on **Crunchy Postgres for Kubernetes** (`k8s-crunchy`), the upstream PGO
that the Percona PostgreSQL operator is forked from:

- The operator always lives in the `postgres-operator` namespace and watches
  every namespace, so `namespace=` picks where the *PostgresCluster* goes.
  Deploying several `k8s-crunchy` keywords reuses that single operator.
- `replicas=N` is the total number of instances, so `replicas=1` is a single
  node cluster. The default is 3.
- `db-version=17` sets `spec.postgresVersion`. The operator only carries images
  for the majors it was built with (15 to 18 in 5.8 and 6.0), and asking for
  another one fails early with the list of what is available. Pass a full image
  reference instead to run your own build.
- Images come from `registry.developers.crunchydata.com` and pull anonymously,
  no account and no imagePullSecret. Their use is covered by the
  [Crunchy Data Developer Program terms](https://www.crunchydata.com/developers/terms-of-use).
- Crunchy tags the GitHub repository before it publishes the images, so the
  newest tag is often not deployable yet. anydbver checks the registry first and
  falls back to the image the checkout ships, or tells you to pick an older
  version. `anydbver versions k8s-crunchy` lists the versions known to work.
- Version 5.8 serves the `v1beta1` PostgresCluster API, 6.0 serves `v1`.
- `psql -U postgres` works inside the `database` container of an instance pod.
  The application user and its password are in the
  `<cluster-name>-pguser-<cluster-name>` secret, and the endpoints are
  `<cluster-name>-primary`, `<cluster-name>-replicas` and
  `<cluster-name>-pgbouncer`.
- Deploying `k8s-minio` alongside it points pgBackRest `repo1` at the MinIO
  bucket, and `repo2` stays on a local volume. PGO writes its replica-create
  backup to `repo1`, so the first backup lands in the bucket right after the
  cluster comes up. `anydbver deploy ... info` prints a `pgbackrest info`
  command to check it.
- **MinIO has to be deployed with TLS**, so pair it with `cert-manager`:
  `k8s-minio:latest,certs=self-signed cert-manager k8s-crunchy:5.8.8`.
  pgBackRest only speaks HTTPS to S3 and fails the whole stanza on a plain HTTP
  endpoint, so a MinIO without certificates is skipped with a warning and the
  cluster keeps its local volume repositories.
- `bucket=`, `region=` and `s3=https://KEY:SECRET@host:port/bucket` override the
  target, the last one for a real S3 or an external MinIO. Certificate
  verification is off, these are test buckets.
- `expose` puts the `<cluster-name>-ha` service (the one Patroni points at the
  leader) on a LoadBalancer, and gives `-replicas` and `-pgbouncer` NodePorts.
  They cannot all be LoadBalancers: k3s binds host port 5432 for each one, so
  the second and third would sit Pending for ever. `-primary` is headless and
  cannot be exposed at all.
- PMM integration is not wired up for Crunchy, it patches Percona CR fields.

### PMM HA on Kubernetes (Tech Preview)

The `k8s-pmm-ha` keyword installs the two-step PMM HA helm stack
(`pmm-ha-dependencies` operators + `pmm-ha`) plus the required
`pmm-secret`. PMM HA itself is **Tech Preview** — not production ready.

```sh
# Default profile (size=small) — fits one k3d node (~8c/12-15GB)
anydbver deploy k3d k8s-pmm-ha:1.4.1

# Explicit small profile + override the admin password
anydbver deploy k3d k8s-pmm-ha:1.4.1,size=small,password=mysecret

# Real multi-node cluster — chart defaults (3x everything, REQUIRED anti-affinity)
anydbver deploy k3d:nodes=3 k8s-pmm-ha:1.4.1,size=full

# Custom helm values on top of the small profile
anydbver deploy k3d k8s-pmm-ha:1.4.1,size=small,values=/path/to/extra.yaml
```

Access the UI through HAProxy:

```sh
kubectl port-forward -n pmm svc/pmm-ha-haproxy 8443:443
# then browse https://localhost:8443  (login: admin / <password>)
```

The `size=small` profile keeps PMM at 3 replicas (so Raft leader election
and HAProxy leader routing remain demonstrable) but drops HAProxy,
PostgreSQL, pgBouncer and VictoriaMetrics to 1 replica each and bumps
ClickHouse to 2 replicas (qan-api2 hangs at startup if the CH cluster
has no remote hosts, so 1x1 deadlocks PMM readiness forever).

### LDAP / Kerberos authentication

```sh
# PSMDB 8.0 with LDAP auth
anydbver deploy ldap  node1 ldap-master:default psmdb:8.0

# Kerberos KDC on node0, PSMDB with GSSAPI on node1
anydbver deploy \
  node0 os:jammy kerberos \
  node1 os:el8 psmdb:latest,kerberos-server=node0
```

### Shared storage with NFS

The `nfs-server` keyword turns a node into a kernel NFSv4 server exporting
`/srv/nfs` (backed by tmpfs inside the container). `nfs-client:server=nodeN`
mounts that export at `/mnt/nfs`.

```sh
# Smallest working example: NFS server on node0, Postgres on node1 with the share mounted.
anydbver deploy nfs node1 pg nfs-client:server=node0

# Custom mount point on the client.
anydbver deploy nfs node1 pg nfs-client:server=node0,mount=/data/shared

# Patroni cluster sharing a pgbackrest repo over NFS.
anydbver deploy nfs \
  node1 pg patroni pgbackrest:repo=/mnt/nfs/pgbackrest nfs-client:server=node0 \
  node2 pg:master=node1 patroni:master=node1 pgbackrest:repo=/mnt/nfs/pgbackrest nfs-client:server=node0 \
  node3 pg:master=node1 patroni:master=node1 pgbackrest:repo=/mnt/nfs/pgbackrest nfs-client:server=node0
```

Notes:
- When an `nfs-client` is attached, `pgbackrest` defaults its repo to that mount (`<mount>/pgbackrest`) automatically — the explicit `pgbackrest:repo=...` above is only needed to override the path. Without an NFS client, the repo defaults to the container-local `/var/lib/pgbackrest`.
- NFSv4 only — v2/v3 are disabled on the server, so `showmount` won't work; use `exportfs -v`.
- The export is tmpfs-backed (overlayfs cannot be NFS-exported). Data is **ephemeral** — destroyed with the container.
- Tear down clients before the server: a client whose server vanishes can leave a stuck mount that wedges `anydbver destroy`. If that happens, `sudo systemctl restart docker` clears it.

### Benchmarking with sysbench

```sh
# Simple: sysbench against a single Percona Server 8.4 node
anydbver deploy ps:8.4  node1 sysbench:latest,mysql=node0

# OLTP R/W against MySQL Router (Group Replication, port 6446)
anydbver deploy \
  node0 ps:8.4,group-replication \
  node1 ps:8.4,group-replication,master=node0 \
  node2 ps:8.4,mysql-router,master=node0 \
  node3 ps:8.4 sysbench:latest,mysql=node2,port=6446,oltprw
```

---

## Docker-image mode

By default anydbver installs from OS packages, the same way you would on
a real machine. When you want unmodified upstream images (fast restart,
specific tag, dev builds) add `docker-image`:

```sh
# Bare flag: use the `version` field as the image tag
anydbver deploy valkey:unstable,docker-image \
  node1 valkey:unstable,docker-image,master=node0 \
  node2 valkey:unstable,docker-image,master=node0

# Explicit image name and tag
anydbver deploy pmm:docker-image=perconalab/pmm-server:dev-latest,port=12443 \
  node1 mysql:latest,docker-image \
  node2 pmm-client:docker-image=perconalab/pmm-client:dev-latest,server=node0,mysql=node1
```

Supported with `docker-image`: MySQL, PostgreSQL, MongoDB, Valkey,
ClickHouse (`clickhouse/clickhouse-server`), MinIO, PMM, PMM client.

---

## Faster repeat deploys (automatic)

anydbver reuses work between nodes and between deploys, with nothing to
configure. A 3-node PXC 8.0 cluster takes about 11 minutes the first time and
about 5.5 minutes the next time on an 8-core laptop.

- **Cache images.** After a successful deploy, a background process builds
  an image with the node's database packages already installed. The next
  deploy of the same software uses it and skips the package install. Covers
  `ps`, `pxc`, `mysql`, `mariadb`, `psmdb`, `mongodb`, `pg`, `ppg` and
  `patroni` nodes.
- **Package download cache.** A shared Squid container caches Percona RPMs
  and Debian packages, so each one is downloaded once.
- **Shared dnf metadata.** EL nodes copy repository metadata refreshed once
  per OS instead of parsing it each.

Switches: `ANYDBVER_NO_CACHE_IMAGES=1`, `ANYDBVER_NO_RPM_CACHE=1`,
`ANYDBVER_NO_DNF_SEED=1`. `anydbver destroy --remove-cache` removes the cache
images and the package cache. See `CACHING.md` for the details.

---

## Managing the environment

```sh
anydbver list                           # show running containers
anydbver exec node0                     # /bin/sh inside node0
anydbver exec node0 -- bash -il         # login bash if available
echo 'show variables' | anydbver exec node1 -- mysql

anydbver destroy                        # tear down everything
anydbver destroy --remove-cache         # and wipe the cache images and package cache
```

### Adding to an existing deployment

Without `--keep`, a new `deploy` tears down the previous one first
(this is intentional — anydbver treats a fresh invocation as a fresh
topology).

With `--keep`, the new node is added on top of the existing one:

```sh
anydbver deploy node0 ps
anydbver deploy --keep node1 ps:master=node0
# node1 is now a replica of node0; node0 was left running
```

### Namespaces (parallel environments)

Give an environment a name so it can coexist with another:

```sh
anydbver --namespace=ns1 deploy ps:8.0
anydbver --namespace=ns2 deploy pg:18
anydbver namespace list
anydbver --namespace=ns1 destroy
```

### Provider selection

- Default: Docker containers.
- `--provider=kubectl`: deploy against an already-running Kubernetes
  cluster. (Does not manage the cluster itself.)

---

## Injecting network faults (chaos)

> **Experimental.** The `chaos` command lets you degrade, partition, or
> kill nodes in a running deployment so you can watch how a cluster reacts
> to a bad network or a dead member — replication lag, failover,
> split-brain, leader re-election, and so on. It is a **hidden** command
> (it won't show in `anydbver --help`); run `anydbver chaos --help` to see
> it.

Chaos works on an environment you have **already deployed**. It shapes the
real network between containers — no redeploy needed — and it is fully
reversible.

### How it works

Faults are applied with Linux `tc`/`netem` **inside each target
container's network namespace**, via a throwaway helper container
(default image `gaiadocker/iproute2`, override with `ANYDBVER_TC_IMAGE`).
This works identically on native Linux and on Docker Desktop / WSL2, with
no host `sudo` and no privileged access to the host network.

- A link is **symmetric**: shaping is applied on both endpoints, so a
  `delay=100ms` link shows up as roughly **200ms round-trip** (each
  one-way trip pays the delay once). Use `chaos measure` to see the real
  numbers.
- Every fault is armed with a **dead-man switch** (`--ttl`, default 3600s)
  so a forgotten fault auto-clears. Pass `--ttl 0` to disable.
- `anydbver destroy` always cleans up: tc shaping dies with each
  container's namespace, and any chaos-paused node is automatically
  unpaused first so the teardown never wedges.

### CLI subcommands

```sh
# Degrade the link between two nodes (symmetric). Any of delay/jitter/loss:
anydbver chaos link node0 node1 delay=120ms jitter=20ms loss=5%

# Fully sever a link (100% packet loss both ways) — partition / split-brain:
anydbver chaos partition node0 node1

# Node lifecycle (docker pause/unpause/kill/start):
anydbver chaos pause node1        # freeze (process still in memory)
anydbver chaos unpause node1
anydbver chaos kill node1         # hard stop (SIGKILL)
anydbver chaos start node1        # bring a stopped node back

# Inspect and measure:
anydbver chaos status             # current shaping per node
anydbver chaos measure node0 node1  # actual RTT + one-way (≈RTT/2) + loss

# Remove every injected fault in the namespace:
anydbver chaos clear
```

### Fault parameters

Any of these `key=value` items can be combined on a `chaos link` (and in
the dashboard). Numeric values also accept a **`min-max` range**
(e.g. `loss=3-6`, `delay=50-200ms`), re-rolled on each apply:

| Param                    | Meaning                                            |
|--------------------------|----------------------------------------------------|
| `delay=100ms`            | Per-direction latency                              |
| `jitter=20ms`            | Latency variation                                  |
| `loss=5%`                | Packet loss                                        |
| `corr=25%` / `losscorr=` | Loss correlation (bursty loss)                     |
| `corrupt=1%`             | Bit-level corruption                               |
| `dup=1%` / `duplicate=`  | Packet duplication                                 |
| `reorder=10%`            | Packet reordering (auto-adds a small delay)        |
| `rate=1mbit` / `bw=`     | Bandwidth cap                                      |

### Interactive dashboard

```sh
anydbver chaos ui                 # serves http://localhost:8080, opens a browser
anydbver chaos ui --port 9090 --flux 8
```

The dashboard is a self-contained web UI (no external JS/CDN) that draws
the namespace as a ring topology. From it you can:

- Click a link to degrade or partition it; **Ctrl/⌘-click** to select and
  act on several links at once.
- Apply latency / loss / jitter / the netem effects above, including
  ranges and **flux** (re-roll ranged values over time for drifting
  conditions).
- **Flap** a link (cycle partition ↔ baseline) and have a degrade and a
  flap coexist on the same link.
- Pause / kill / start nodes, or turn on the **chaos monkey** to randomly
  disrupt and recover nodes on an interval.
- **Measure** induced-vs-actual latency on a link.

The dashboard clears all faults on exit (Ctrl-C) and via an inactivity
dead-man timer, so a closed laptop can't leave a cluster crippled.

### Example: trigger a Patroni failover

```sh
# Deploy a 3-node Patroni cluster, then partition the leader off:
anydbver deploy ppg:17 patroni:cluster=c1 \
  node1 ppg:17,master=node0 patroni:master=node0,cluster=c1 \
  node2 ppg:17,master=node0 patroni:master=node0,cluster=c1
anydbver chaos partition node0 node1   # cut node0 off from node1
anydbver chaos partition node0 node2   # ...and node2 → node0 loses quorum
# watch a new leader get elected, then heal:
anydbver chaos clear
```

---

## Getting help from the CLI

The CLI knows all the keywords, aliases, and subcommands it supports.
Use it — it is the ground truth:

```sh
anydbver deploy help                # top-level
anydbver deploy help keywords       # all products
anydbver deploy help percona-server # one product: options + example
anydbver deploy help k8s-psmdb      # resolves the alias, shows examples
anydbver test list                  # every test command you can copy
```

---

## Troubleshooting

- **Nothing runs / "cannot connect to Docker daemon".** Your user is not
  in the `docker` group. Add it and re-login.
- **"Unknown keyword / unknown option".** Run
  `anydbver deploy help <keyword>` — option names vary between
  products. Typos are the most common cause.
- **`anydbver update` keeps failing.** Check network access to GitHub;
  the version DB is fetched from
  `https://github.com/zelmario/anydbver/raw/master/anydbver_version.sql`.
- **Suspect a stale cache image.** `anydbver destroy --remove-cache`
  removes the cache images and the package cache. Deploy with
  `ANYDBVER_NO_CACHE_IMAGES=1` to compare against a fresh install.
- **Port conflicts.** Use `expose=<host-port>` / `port=<host-port>` to
  choose a free host port instead of the default.
- **PMM page opens over HTTP and refuses to log in.** On Docker Desktop
  this is a known UI limitation; hand-edit the URL to `https://...`.

---

## Where to go next

- `README.md` — install, upgrade, binaries layout
- `MONGO.md` — full MongoDB sharded-cluster example
- `CACHING.md` — cache-image system for faster restarts
- `anydbver deploy help keywords` — the authoritative product list
