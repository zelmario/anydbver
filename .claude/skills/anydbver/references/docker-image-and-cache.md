# `docker-image` mode + automatic deploy caches

> Verified on 2026-12-18 against `instructions.md`, `CACHING.md` and the code.

## `docker-image` modifier

By default anydbver installs from OS packages (mimics a real-machine deploy). Add `docker-image` as a flag (or `docker-image=registry/image:tag` with a value) to use an unmodified upstream container instead.

```sh
# Bare flag — version is the tag
anydbver deploy valkey:unstable,docker-image \
  node1 valkey:unstable,docker-image,master=node0 \
  node2 valkey:unstable,docker-image,master=node0

# Explicit image and tag
anydbver deploy pmm:docker-image=perconalab/pmm-server:dev-latest,port=12443 \
  node1 mysql:latest,docker-image \
  node2 pmm-client:docker-image=perconalab/pmm-client:dev-latest,server=node0,mysql=node1

# MinIO is almost always docker-image
anydbver deploy minio:docker-image  node1 pg pgbackrest:s3=node0
```

**Supported with `docker-image`:** `mysql`, `postgresql`, `psmdb` / `mongo`, `valkey`, `clickhouse`, `minio`, `pmm-server`, `pmm-client`.

**CPU limits.** `cpus=N` limits the container (the global `--cpus` is the default since v0.1.47), `cpuset=0-3` pins it to cores. Only `cpuset` shrinks the core count the processes see, so it is what reduces PMM's Go thread pools. PMM's nginx is capped at one worker per allowed CPU, 2 when unlimited, because `worker_processes auto` ignores both limits. On K8s, `k3d:cpus=2` (or the global `--cpus`) limits each k3d node container, and `k8s-pmm:<ver>,cpus=1` sets the PMM pod's CPU limit and caps its nginx workers the same way.

**What `docker-image` changes:**
- Skips the `dnf` / `apt` package install entirely.
- Skips the `opts-file` overlay merge into `/etc/<dbconf>` — **custom config snippets are silently ignored**. If you need a custom `my.cnf`, drop `docker-image` and use the package install path.
- Faster restart and fully reproducible (no package mirror state).
- The value of `docker-image=` can be a full `registry/image:tag`. Bare `docker-image` (no value) reuses the keyword's `version` field as the tag — only useful when the version string is a valid Docker tag.

**When to use it:**
- You explicitly want unmodified upstream behavior (testing a CVE on stock MySQL).
- You're using a dev/nightly image (`perconalab/pmm-server:dev-latest`).
- Speed: rebuild loops where you don't need the package-install path.

**When not to:**
- Custom my.cnf / postgresql.conf / mongod.conf via `opts-file`.
- Anything that depends on systemd services (the unmodified upstream image runs the binary directly).

## Automatic deploy caches

Repeat deploys are faster with nothing to type. Measured on an idle 20-core host, the next deploy of the same software takes 200 s instead of 255 s for 3-node PXC 8.0, 43 s instead of 113 s for a 3-node PSMDB replica set, and 63 s instead of 84 s for a PostgreSQL primary + replica. The first deploy costs about the same as before. Details in `CACHING.md`.

**Cache images.** After a successful deploy, anydbver starts a detached `anydbver cache-build` process and prints:

```text
Building 2 cache image(s) in the background, so the next deploy of this software skips the package install (log: ~/.cache/anydbver/cache-build/build.log)
```

It runs the playbook with `install_only` on a throwaway node (namespace `cachebuild-<hash>`) and commits it as `<user>/anydbver-cache:<hash>`. The next deploy prints `Using cache image ... its packages are already installed`. The database is never initialized in the image.

- Only nodes whose keywords are all database servers get one: `ps`, `pxc`, `mysql`, `mariadb`, `psmdb`, `mongodb`, `pg`, `ppg`, `patroni`. Anything else on the node (pmm-client, proxysql, haproxy, pbm...) means a normal install.
- The key covers OS, node image, ansible image, version DB and keywords. A release or `anydbver update` means new images, never a stale minor version.
- Nodes with different keyword args get different images: `pxc:8.0,clustercheck` and `pxc:8.0,master=node0,galera` are two images.
- 12 newest kept; a failed build is not retried for 24 h (marker in `~/.cache/anydbver/cache-build/<hash>.failed`).
- A deploy started while the build still runs simply installs as usual.

**Package download cache.** One Squid container per user, `anydbver-rpm-cache-<user>`, volume of the same name, 10 GB. It joins the namespace network only while the playbook runs, and the nodes' `proxy=` line in `dnf.conf` (or `/etc/apt/apt.conf.d/00anydbver-rpm-cache`) exists only for that time. Caches HTTP repos (repo.percona.com, Debian mirrors); HTTPS repos pass through uncached. Destroy disconnects it first so it never goes down with a namespace.

**Switches.** `ANYDBVER_NO_CACHE_IMAGES=1`, `ANYDBVER_NO_RPM_CACHE=1`, `ANYDBVER_NO_DNF_SEED=1`. Use the first to rule out a cache image when a repro behaves oddly. `anydbver destroy --remove-cache` removes the cache images and the package cache.

**Legacy syntax.** `install <product>`, `cache:<name>`, `LOCAL_REPO_CACHE` and `ANYDBVER_CACHE_OS_IMG` come from the Python/LXD anydbver and do nothing in the Go CLI. Don't suggest them.

## Shared dnf metadata (automatic, EL nodes)

anydbver runs `dnf makecache` once per EL version (el8, el9, el10) and every node copies the result instead of parsing BaseOS, AppStream and EPEL metadata itself. The seed lives in `~/.cache/anydbver/data/dnf-seed/<os>-<arch>` (a symlink to the current copy).

- Younger than 6 h: used as is.
- 6 to 24 h: used without waiting; a detached `anydbver-dnf-seed-<user>-<os>` container refreshes it for the next deploy.
- Older or missing: refreshed while the containers are created (`Refreshing dnf metadata for el8 once, in parallel with node creation`); the playbook waits for it.

Turn the seed off with `ANYDBVER_NO_DNF_SEED=1` if you suspect stale metadata.

## Decision rules

| Situation | Use |
|-----------|-----|
| Single deploy, throwaway | Plain `anydbver deploy` |
| Repeated deploys of the same stack | Plain `anydbver deploy`; the second one uses cache images |
| Repro looks different from a fresh install | `ANYDBVER_NO_CACHE_IMAGES=1 anydbver deploy ...` |
| Need unmodified upstream image | `docker-image` |
| Need custom `my.cnf` etc. | Plain (no `docker-image`) — the `opts-file` overlay only runs in package mode |
