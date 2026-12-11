# Products and aliases

> Verified on 2026-10-20 against `anydbver_version.sql` and `anydbver deploy help keywords`. Run that command for the live, authoritative list.
>
> To discover deployable versions, prefer **`anydbver versions [software]`** (added in v0.1.37): `anydbver versions` for an overview, `anydbver versions psmdb` for the full per-major list, plus `--latest`, `--os`, `--arch`, `--all`, `--json`.

## Databases

| Keyword                   | Aliases                       | What it is                                |
|---------------------------|-------------------------------|-------------------------------------------|
| `percona-server`          | `ps`, `percona-server-mysql`  | Percona Server for MySQL                  |
| `percona-xtradb-cluster`  | `pxc`                         | Percona XtraDB Cluster (Galera)           |
| `mysql`                   |                               | Oracle MySQL Community                    |
| `mariadb`                 |                               | MariaDB                                   |
| `mydb`                    |                               | MySQL-family variant (same options as `mysql`) |
| `postgresql`              | `pg`, `postgres`              | PostgreSQL from PGDG                      |
| `percona-postgresql`      | `ppg`, `percona-postgres`     | Percona Distribution for PostgreSQL       |
| `percona-server-mongodb`  | `psmdb`                       | Percona Server for MongoDB                |
| `percona-search-mongodb`  | `mongot`                      | mongot (vector + full-text search) on the psmdb node |
| `mongodb`                 | `mongodb-community`           | MongoDB Community (repo.mongodb.org)      |
| `valkey`                  |                               | Valkey (Redis fork)                       |
| `clickhouse`              | `clickhouse-server`           | ClickHouse (packages.clickhouse.com)      |

**`clickhouse`** installs from the official repository on EL 8/9/10, jammy, noble and bookworm, x86_64 and aarch64. Rows cover the LTS series from 25.3 and regular series from 26.4 (`anydbver versions clickhouse`). A node without `master=` is the cluster root; `master=nodeN` joins it. Every node lists all members of cluster `cluster1` (`cluster=` to rename, `shard=N` for more shards) with `internal_replication` on, so `ON CLUSTER` DDL, `ReplicatedMergeTree` and `Distributed` work right away. With 3+ nodes the root and the next two run a 3-member Keeper, otherwise the root runs one (v0.1.49+). Admin is `default` / `verysecretpassword1^`, and `clickhouse-client` on the node is preconfigured with it. `clickhouse:<ver>,docker-image` runs `clickhouse/clickhouse-server`.

**`mongodb` takes the same options as `psmdb`** (`replica-set=`, `master=`, `role=shard|cfg`, `mongos-cfg:`/`mongos-shard:`, `user=`, `password=`, `docker-image`), installs from MongoDB's own yum repo on EL 8/9/10, x86_64 and aarch64, and covers 5.0 to 9.0, including 8.2 and 9.0 which Percona does not ship. Use it to compare the same version on Community and PSMDB (`psmdb:8.0.32` vs `mongodb:8.0.32`). LDAP and Kerberos are Enterprise features in MongoDB, so `ldap-server=`/`kerberos-server=` stay PSMDB-only. `mongodb:<ver>,docker-image` runs the official `mongo` image.

**`mongot` needs `psmdb:8.3+` with `replica-set=` on the same node, el8 or el9 only** (Percona ships no el10 or Debian/Ubuntu PSMDB 8.3 rows here). Put `mongot` on every replica set member: `node0 os:el9 psmdb:8.3,replica-set=rs0 mongot node1 os:el9 psmdb:8.3,replica-set=rs0,master=node0 mongot`. The role sets `mongotHost`/`searchIndexManagementHostAndPort` to `localhost:27028`, creates user `mongot` (role `searchCoordinator`, password = psmdb `password=`), and waits for `curl localhost:8080/health` = SERVING. Sharded clusters are not wired. Versions: `anydbver versions mongot`.

## Replication / HA / proxies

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

## Backup

| Keyword                                  | Alias  | What it is                                |
|------------------------------------------|--------|-------------------------------------------|
| `pgbackrest`                             |        | PostgreSQL backup tool                    |
| `barman`                                 |        | PostgreSQL backup manager                 |
| `percona-backup-mongodb`                 | `pbm`  | MongoDB backup tool                       |
| `percona-xtrabackup`                     | `pxb`  | Hot backup tool for MySQL / Percona Server |

## Monitoring / Observability

| Keyword              | Aliases | What it is                              |
|----------------------|---------|-----------------------------------------|
| `pmm-server`         | `pmm`   | Percona Monitoring and Management server (always a docker-image node, a floating tag like `pmm:3` is pulled) |
| `pmm-client`         |         | Percona Monitoring and Management agent |
| `coroot-server`      | `coroot` | Coroot observability server (open-source PMM alternative) |
| `coroot-client`      | `coroot-agent` | Registers a database with a Coroot server; installs nothing on the node |
| `k8s-pmm`            |         | PMM running inside Kubernetes           |

## Object storage

| Keyword       | What it is                             |
|---------------|----------------------------------------|
| `minio`       | MinIO S3-compatible storage            |
| `k8s-minio`   | MinIO inside Kubernetes                |

## Shared filesystem

| Keyword        | Aliases | What it is                                          |
|----------------|---------|-----------------------------------------------------|
| `nfs-server`   | `nfs`   | NFSv4 server exporting `/srv/nfs` (tmpfs-backed). New in v0.1.33. |
| `nfs-client`   |         | Mount the export at `/mnt/nfs` (or `mount=/path`)   |

## Auth / directory

| Keyword        | What it is                                 |
|----------------|--------------------------------------------|
| `ldap`         | OpenLDAP server                            |
| `ldap-master`  | Point a client node at an LDAP server      |
| `kerberos`     | Kerberos (Samba-based) KDC                 |

## Kubernetes

| Keyword                          | Aliases                  | What it is                           |
|----------------------------------|--------------------------|--------------------------------------|
| `k3d`                            |                          | Create a nested k3d cluster          |
| `cert-manager`                   |                          | TLS cert management in k8s           |
| `percona-server-mysql-operator`  | `k8s-ps`, `k8s-mysql`    | MySQL operator                       |
| `percona-xtradb-cluster-operator`| `k8s-pxc`                | PXC operator                         |
| `percona-server-mongodb-operator`| `k8s-psmdb`, `k8s-mongo` | PSMDB operator                       |
| `percona-postgresql-operator`    | `k8s-pg`                 | PostgreSQL operator                  |
| `cloudnative-pg-operator`        | `k8s-cnpg`, `cnpg`       | CloudNativePG operator               |
| `crunchy-postgres-operator`      | `k8s-crunchy`, `crunchy` | Crunchy Postgres for Kubernetes (PGO) |
| `k8s-pmm`                        |                          | PMM inside k8s                       |
| `k8s-pmm-ha`                     | `pmm-ha`                 | PMM HA (Tech Preview) on k8s         |

## Benchmark

| Keyword     | What it is                     |
|-------------|--------------------------------|
| `sysbench`  | Database benchmark driver      |

## Special keywords (not products)

These shape the deploy command without being installed on a node:

| Keyword            | What it does |
|--------------------|--------------|
| `os:<name>`        | Set the base OS for the next node block. Values: `el7`, `el8`, `el9`, `el10`, `jammy`, `focal`, `noble`, `bookworm`, `sles15`, etc. |

**SUSE (`os:sles15`, aliases `sles` / `suse` / `suse15`) is bare-OS only.** It gives a real SLES 15 SP7 node (SLE BCI base image, no subscription needed) with systemd, sshd and `zypper`, but **no product can be installed on it** — nobody publishes zypper repos anydbver can consume, so the version DB has no `sles15` rows. `anydbver deploy node0 os:sles15 pg:17` fails fast with an explanatory message. Offer it only for reproducing SLE-specific behaviour by hand (`anydbver exec node0 -- zypper -n install ...`); for anything needing a database, steer to an EL or Debian OS.
| `install <product>`| Run only the install steps; don't start/configure. Used with `cache:` to bake a reusable image. |
| `cache:<name>`     | Bake (first deploy) or reuse (subsequent) a pre-built container image. |
| `default`          | Alias for `node0` in `master=default`, `ldap-master=default`, `master:default`. |

## Top-level commands

```sh
anydbver deploy ...                # bring up nodes
anydbver list                      # show running containers in the current namespace
anydbver exec <node> [-- <cmd>]    # run a command inside a node
anydbver destroy [--remove-cache]  # tear down current namespace (and optionally cache images)
anydbver namespace list            # list all namespaces with running containers
anydbver update                    # refresh the local version DB from GitHub master
anydbver shell                     # enter a container with kubectl + helm wired up
anydbver test list                 # list every built-in test recipe
anydbver deploy help keywords      # all keywords (canonical)
anydbver deploy help <keyword>     # subcommands + verbatim CLI examples
anydbver --version                 # binary version
```

## Default versions (snapshot, will rot)

`:latest` (or a bare keyword) does **not** pick the newest version in the DB. It
deploys the newest **lts** series in the `version_series` table, or the newest
**ga** one where the vendor has no LTS track, then the newest patch of that series.
Series marked `preview` or `eol`, and series with no row at all, are never picked.
Operators and tools without rows fall back to the keyword's `arg_default`. The
deploy log prints what it picked (`percona-server: no version given, deploying 9.7
(newest LTS series)`). Check a series with
`sqlite3 ~/.config/anydbver/anydbver_version.db "select * from version_series"`.
Defaults on 2026-10-20:

| Product | `latest` resolves to |
|---------|----------------------|
| `ps`            | 9.7.x (LTS)   |
| `mysql`         | 9.7.x (LTS)   |
| `mariadb`       | 12.3.x (LTS)  |
| `pxc`           | 8.4.x         |
| `pg`            | 18.x          |
| `ppg`           | 18.x          |
| `psmdb`         | 8.0.x         |
| `mongodb`       | 9.0.x         |
| `clickhouse`    | 26.8.x (LTS)  |
| `pbm`           | newest 2.x    |
| `mongot`        | newest 1.70.x |
| `pmm-client`    | newest 3.x    |
| `k8s-pg`        | 3.1.0         |
| `k8s-pxc`       | 1.20.0        |
| `k8s-psmdb`     | 1.23.1        |
| `k8s-ps`        | 1.2.0         |
| `k8s-cnpg`      | 1.30.1        |
| `k8s-crunchy`   | 6.0.2         |
| `cert-manager`  | 1.21.2        |

**Older or non-LTS series are never reached through `latest`.** Pin them:
`ps:8.4`, `mysql:8.0`, `mysql:26.7`, `pxc:9.7`, `mariadb:13.1`, `psmdb:8.3`,
`pmm-client:2`. `anydbver versions <software> --latest` lists the newest patch per
series, which is a different thing from what `:latest` deploys.

If a deploy command says `:latest` and the user is reproducing a bug, **replace it with an explicit patch version** and confirm with `anydbver deploy help <keyword>` which patch your build's version DB has.

## Architecture (Apple Silicon)

Containers share the host kernel, so an arm64 Mac can only install aarch64
packages, and the version DB carries aarch64 rows for a subset of what x86_64
has. `ps`, `mysql`, `mariadb`, `psmdb`, `pbm`, `pg`, `ppg` and `pmm-client` all
have aarch64 builds. `pxc` (8.0, 8.4, 9.7) and `pxb` (8.0, 8.4) gained aarch64
rows in October 2026, but only the newest patch of each series, so older PXC and
xtrabackup versions are still x86_64 only.

Check before promising a version:

```
anydbver versions ps --arch aarch64
```

Since v0.1.42 a version that exists only for x86_64 is refused up front, naming
the arch and listing what this machine can install. Older builds died minutes
later inside the ansible role with `'dict object' has no attribute ''`.
