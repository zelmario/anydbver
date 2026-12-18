package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	anydbver_common "github.com/zelmario/anydbver/pkg/common"
	"github.com/zelmario/anydbver/pkg/runtools"
)

// Every EL node used to download and parse the BaseOS, AppStream, extras and
// EPEL metadata on its own: about 48 s of wall time and 32 s of CPU per node.
// With 10 nodes on 8 cores that alone took 7 minutes and pushed sharded
// clusters past the ansible timeout. Now anydbver runs "dnf makecache" once per
// OS and architecture into a host directory, and each node copies the result,
// including the parsed .solv files, into its own /var/cache/dnf.
//
// A seed younger than dnfSeedTTL is used as is. Up to dnfSeedMaxAge the deploy
// still uses it without waiting, and a detached container refreshes it for the
// next deploy. dnf itself trusts metadata for 48 hours, but EPEL removes
// superseded packages daily, so an older seed is refreshed before the playbook
// runs. That refresh overlaps container creation instead of blocking it: on a
// busy host it took over 4 minutes. Set ANYDBVER_NO_DNF_SEED=1 to turn the
// seed off.
//
// Each refresh writes a new directory and points the <os>-<arch> symlink at
// it, so a node that is copying the seed never sees it replaced under it.
// Directories that are no longer current are removed an hour later.

const (
	dnfSeedTTL       = 6 * time.Hour
	dnfSeedMaxAge    = 24 * time.Hour
	dnfSeedMountPath = "/var/cache/anydbver-dnf-seed"
	dnfSeedStamp     = ".anydbver-seed"
)

var dnfSeedOS = map[string]bool{"el8": true, "el9": true, "el10": true}

func dnfSeedEnabled() bool {
	return os.Getenv("ANYDBVER_NO_DNF_SEED") == ""
}

func dnfSeedRoot(logger *log.Logger) string {
	return filepath.Join(anydbver_common.GetCacheDirectory(logger), "data", "dnf-seed")
}

// dnfSeedArch matches ansible_architecture, which the playbook uses to find
// the seed.
func dnfSeedArch() string {
	if runtime.GOARCH == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

// dnfSeedAge returns how old the seed is, and false when there is none.
func dnfSeedAge(logger *log.Logger, key string) (time.Duration, bool) {
	fi, err := os.Stat(filepath.Join(dnfSeedRoot(logger), key, dnfSeedStamp))
	if err != nil {
		return 0, false
	}
	return time.Since(fi.ModTime()), true
}

// dnfSeedScript runs makecache in a throwaway container from the node image.
// Everything happens inside the container because the files are owned by
// root.
func dnfSeedScript(key string) string {
	return fmt.Sprintf(`set -e
cd /seed
new=%[1]s.$(date +%%s).$(hostname)
dnf -q makecache >/dev/null
mkdir -p "$new"
cp -a /var/cache/dnf/. "$new"/
touch "$new"/%[2]s
if [ -d %[1]s ] && [ ! -L %[1]s ]; then mv %[1]s %[1]s.legacy.$(hostname); fi
ln -sfn "$new" %[1]s.link.$(hostname)
mv -T %[1]s.link.$(hostname) %[1]s
cur=$(readlink %[1]s)
now=$(date +%%s)
for d in %[1]s.*; do
  [ "$d" != "$cur" ] && [ -e "$d" ] && [ $((now - $(stat -c %%Y "$d"))) -gt 3600 ] && rm -rf "$d"
done
true`, key, dnfSeedStamp)
}

func dnfSeedArgs(logger *log.Logger, osver string, user string, detached bool) []string {
	key := osver + "-" + dnfSeedArch()
	args := []string{"docker", "run", "--rm"}
	if detached {
		// One background refresh per OS at a time: a second deploy that finds
		// the name taken simply skips it.
		args = append(args, "-d", "--name", "anydbver-dnf-seed-"+strings.ReplaceAll(user, ".", "-")+"-"+key)
	}
	return append(args,
		"--platform", "linux/"+runtime.GOARCH,
		"-v", dnfSeedRoot(logger)+":/seed:z",
		anydbver_common.GetDockerImageName(osver, user),
		"bash", "-c", dnfSeedScript(key),
	)
}

// seedDnfMetadata starts the refreshes the deployment needs and returns a
// function that waits for the ones the playbook can't run without. Call the
// returned function right before the playbook. Failures only cost speed: the
// nodes fall back to fetching metadata themselves.
func seedDnfMetadata(logger *log.Logger, containers []ContainerConfig) func() {
	noop := func() {}
	if !dnfSeedEnabled() {
		return noop
	}
	user := anydbver_common.GetUser(logger)
	blocking := map[string]bool{}
	background := map[string]bool{}
	for _, c := range containers {
		if c.Provider != "docker" || !dnfSeedOS[c.OSVersion] {
			continue
		}
		age, ok := dnfSeedAge(logger, c.OSVersion+"-"+dnfSeedArch())
		switch {
		case !ok || age >= dnfSeedMaxAge:
			blocking[c.OSVersion] = true
		case age >= dnfSeedTTL:
			background[c.OSVersion] = true
		}
	}
	if len(blocking) == 0 && len(background) == 0 {
		return noop
	}
	os.MkdirAll(dnfSeedRoot(logger), 0755)

	for osver := range background {
		if blocking[osver] {
			continue
		}
		args := dnfSeedArgs(logger, osver, user, true)
		if _, err := runtools.RunGetOutput(logger, args, "Error starting the dnf metadata refresh", regexp.MustCompile("is already in use"), false, map[string]string{}, 60); err != nil {
			logger.Printf("Warning: could not start a background refresh of the %s dnf metadata seed: %v\n", osver, err)
		}
	}
	if len(blocking) == 0 {
		return noop
	}

	var wg sync.WaitGroup
	for osver := range blocking {
		wg.Add(1)
		go func(osver string) {
			defer wg.Done()
			fmt.Printf("Refreshing dnf metadata for %s once, in parallel with node creation; all %s nodes reuse it\n", osver, osver)
			start := time.Now()
			args := dnfSeedArgs(logger, osver, user, false)
			if _, err := runtools.RunPipe(logger, args, "Error refreshing dnf metadata", regexp.MustCompile("ignore this"), false, map[string]string{}, 600); err != nil {
				logger.Printf("Warning: could not refresh the dnf metadata seed for %s, each node fetches its own: %v\n", osver, err)
				return
			}
			fmt.Printf("dnf metadata for %s ready in %s\n", osver, time.Since(start).Round(time.Second))
		}(osver)
	}
	return wg.Wait
}

// dnfSeedVolume is the docker run argument that gives a node read-only access
// to all seeds. The parent directory is mounted, not a single seed, so a node
// copies whatever seed is current when its playbook starts.
func dnfSeedVolume(logger *log.Logger, osver string) []string {
	if !dnfSeedEnabled() || !dnfSeedOS[osver] {
		return nil
	}
	return []string{"-v", dnfSeedRoot(logger) + ":" + dnfSeedMountPath + ":ro,z"}
}
