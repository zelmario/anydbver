# How anydbver speeds up deploys

A 3-node PXC 8.0 cluster took 8 to 11 minutes on a busy 8-core laptop. Most
of that time was not the database: every node downloaded the same RPMs,
unpacked them, and parsed the same repository metadata, all at once on the
same CPUs.

anydbver now does that work once and reuses it. All of it is automatic. You
only need this page to understand what you see in the output, or to turn a
mechanism off.

Measured on an idle 20-core Linux host, el8 nodes, v0.1.56 against the new
code. "Cached" is the next deploy of the same software:

| Deploy | v0.1.56 | First deploy | Cached |
|---|---|---|---|
| PXC 8.0, 3 nodes (galera) | 254 s, 256 s | 270 s | 200 s |
| PSMDB 8.0, 3-node replica set | 113 s | 101 s | 43 s |
| PostgreSQL 17, primary + replica | 84 s | 82 s | 63 s |

On a busy 8-core WSL2 laptop the gap is wider: PSMDB went from 290 s to 142 s.

The first deploy costs about the same as before. With the package cache
already holding the PXC RPMs (another user or cluster downloaded them), a
first PXC deploy took 237 s. The rest of a cached deploy is the cluster
itself: starting the database and, for PXC, SST to the joiners one at a time.

## 1. Cache images: install the packages once

The slowest step of a deploy is the package install, about 4 minutes per node
on a 3-node cluster. A cache image is the node image with the database
packages already installed.

After a successful deploy, anydbver builds the cache images that were missing
in a detached background process. The deploy itself never waits for one:

```text
Building 2 cache image(s) in the background, so the next deploy of this software skips the package install (log: ~/.cache/anydbver/cache-build/build.log)
```

The next deploy with the same software uses them:

```text
Using cache image zelmar/anydbver-cache:3d96f53680c6... for [pxc:8.0,clustercheck]: its packages are already installed
```

How it works:

* A throwaway node from the regular node image runs the playbook with
  `install_only`, and anydbver commits the result. The database is never
  initialized in the image: the real deploy configures and starts it.
* The key covers the OS, node image, ansible image, version database and the
  node's keywords. A new anydbver release or `anydbver update` starts new
  images, so you never get an older minor version from a stale image.
* Only database server keywords are cached: `ps`, `pxc`, `mysql`, `mariadb`,
  `psmdb`, `mongodb`, `pg`, `ppg` and `patroni`. A node with any other keyword
  (pmm-client, proxysql, haproxy, and so on) installs from scratch.
* anydbver keeps the 12 newest images. Each adds about 1 GB on top of the
  node image for PXC 8.0, mostly the server binaries. A build that fails is
  not retried for 24 hours.

Remove the images, together with the package cache below:

```sh
anydbver destroy --remove-cache
```

Turn cache images off:

```sh
export ANYDBVER_NO_CACHE_IMAGES=1
```

## 2. Package download cache

Every node used to download its own packages: a 3-node PXC cluster fetched the
same 154 MB of Percona RPMs three times, and every redeploy fetched them again.

anydbver runs one Squid container per user, `anydbver-rpm-cache-<user>`, with a
10 GB cache on the Docker volume of the same name. While a playbook runs, the
container joins the namespace network and each node gets a `proxy=` line in
`dnf.conf` (or an apt proxy file). Both go away when the playbook ends, so a
finished node never depends on the cache.

* Packages from plain HTTP repositories are cached: repo.percona.com and the
  Debian mirrors. Repository metadata is always fetched fresh.
* HTTPS repositories (Rocky BaseOS and AppStream, EPEL, PGDG) go through the
  proxy as an uncached tunnel.
* Three nodes asking for the same RPM wait for one download.

Measured with PXC 8.0: the RPM download took 44 s with an empty cache and 13 s
from the cache. Turn it off:

```sh
export ANYDBVER_NO_RPM_CACHE=1
```

## 3. Shared dnf metadata for EL nodes

Every EL node used to download and parse the BaseOS, AppStream, extras and
EPEL metadata on its own, about 48 s of CPU-bound work per node. On an 8-core
machine a 10-node sharded cluster spent 7 minutes there and then hit the
playbook timeout.

anydbver runs `dnf makecache` once per EL version (el8, el9, el10) and
architecture. The result lives in `~/.cache/anydbver/data/dnf-seed/`, and each
node copies it into its own `/var/cache/dnf`.

* A seed younger than 6 hours is used as is.
* Up to 24 hours old, the deploy still uses it without waiting, and a
  detached `anydbver-dnf-seed-<user>-<os>` container refreshes it for the next
  deploy.
* Older or missing, anydbver refreshes it while it creates the containers,
  and waits for it only right before the playbook. On a busy host the refresh
  alone took over 4 minutes.

EPEL removes superseded packages daily, which is why the seed is not reused
for longer: stale metadata can point at RPMs that are gone. To turn it off:

```sh
export ANYDBVER_NO_DNF_SEED=1
```

## 4. Ansible pipelining

Ansible sends each module over the open SSH connection instead of copying it to
a temporary file first. On a 3-node deploy that halves the overhead of each
task, from 1.3 s to 0.6 s, and a cluster deploy runs about 70 tasks.

## What used to be here

Older versions of this page described an `install` keyword, a `cache:<name>`
keyword, `LOCAL_REPO_CACHE` with a hand-made nginx proxy, and
`ANYDBVER_CACHE_OS_IMG`. Those belonged to the Python and LXD version of
anydbver and do nothing in the current one. The mechanisms above replace them.
