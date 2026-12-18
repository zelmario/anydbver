package main

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"os"
	"regexp"
	"strings"

	anydbver_common "github.com/zelmario/anydbver/pkg/common"
	"github.com/zelmario/anydbver/pkg/runtools"
)

// Every node used to download its packages on its own: a 3-node PXC cluster
// fetched the same 154 MB of Percona RPMs three times, and every redeploy
// fetched them again. Now one Squid container per user caches package
// downloads for all namespaces. It is connected to a namespace network only
// while that namespace's playbook runs, and the nodes' dnf/yum/apt proxy line
// exists only for that time too, so a finished node never depends on it.
//
// Only plain HTTP repositories are cached (repo.percona.com, Debian mirrors).
// HTTPS repositories go through the proxy as an uncached tunnel. Set
// ANYDBVER_NO_RPM_CACHE=1 to turn the cache off. "anydbver destroy
// --remove-cache" removes it with its volume.

const (
	rpmCacheImage = "ubuntu/squid:6.6-24.04_edge"
	rpmCacheAlias = "anydbver-rpm-cache"
	rpmCacheURL   = "http://" + rpmCacheAlias + ":3128"
)

const rpmCacheConfig = `# anydbver package download cache. Nodes reach it only while a playbook runs.
http_port 3128
acl localnet src 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 fc00::/7 fe80::/10
acl SSL_ports port 443
acl Safe_ports port 80 443
acl CONNECT method CONNECT
http_access deny !Safe_ports
http_access deny CONNECT !SSL_ports
http_access allow localnet
http_access deny all

cache_mem 64 MB
maximum_object_size 4 GB
maximum_object_size_in_memory 1 MB
cache_dir ufs /var/spool/squid 10000 16 256
cache_replacement_policy heap LFUDA
# Three nodes asking for the same package wait for one download.
collapsed_forwarding on
# Keep downloading a package even when the node that asked for it gives up.
quick_abort_min -1 KB
range_offset_limit -1

# Repository metadata changes in place, packages never do.
refresh_pattern -i (/repodata/|repomd\.xml|/Release(\.gpg)?$|/InRelease$|/Packages(\.gz|\.xz|\.bz2)?$|/Sources) 0 0% 0
refresh_pattern -i \.(rpm|drpm|deb|udeb)$ 129600 100% 129600 override-expire override-lastmod ignore-reload ignore-no-store ignore-private
refresh_pattern . 0 20% 4320

coredump_dir /var/spool/squid
`

// rpmCacheSetScript and rpmCacheUnsetScript run on every node through an
// ad-hoc ansible shell command, so they avoid single quotes. /etc/yum.conf is
// a symlink to dnf.conf on EL8+, and sed -i would replace it with a copy.
const rpmCacheSetScript = `for f in /etc/dnf/dnf.conf /etc/yum.conf; do ` +
	`[ -f $f ] && [ ! -L $f ] && ! grep -q "^proxy=" $f && echo proxy=` + rpmCacheURL + ` >> $f; done; ` +
	`[ -d /etc/apt/apt.conf.d ] && echo "Acquire::http::Proxy \"` + rpmCacheURL + `\";" > /etc/apt/apt.conf.d/00anydbver-rpm-cache; true`

const rpmCacheUnsetScript = `for f in /etc/dnf/dnf.conf /etc/yum.conf; do ` +
	`[ -f $f ] && [ ! -L $f ] && sed -i "\#^proxy=` + rpmCacheURL + `\$#d" $f; done; ` +
	`rm -f /etc/apt/apt.conf.d/00anydbver-rpm-cache; true`

func rpmCacheEnabled() bool {
	return os.Getenv("ANYDBVER_NO_RPM_CACHE") == ""
}

func rpmCacheName(logger *log.Logger) string {
	return "anydbver-rpm-cache-" + strings.ReplaceAll(anydbver_common.GetUser(logger), ".", "-")
}

func rpmCacheVolume(logger *log.Logger) string {
	return rpmCacheName(logger)
}

func rpmCacheConfigHash() string {
	h := sha256.Sum256([]byte(rpmCacheImage + "\n" + rpmCacheConfig))
	return hex.EncodeToString(h[:])[:12]
}

// ensureRpmCache starts the cache if needed and connects it to the namespace
// network. It returns the proxy URL for the nodes, or "" when the cache is off
// or could not start: the deploy then downloads directly, as before.
func ensureRpmCache(logger *log.Logger, namespace string) string {
	if !rpmCacheEnabled() {
		return ""
	}
	env := map[string]string{}
	name := rpmCacheName(logger)
	hash := rpmCacheConfigHash()

	// A cache from an older anydbver with another config is replaced; the
	// volume, and the packages in it, stay.
	out, _ := runtools.RunGetOutput(logger, []string{"docker", "inspect", "-f", `{{.State.Running}} {{index .Config.Labels "anydbver.config"}}`, name},
		"", regexp.MustCompile("No such"), false, env, runtools.COMMAND_TIMEOUT)
	fields := strings.Fields(out)
	exists := len(fields) == 2 && (fields[0] == "true" || fields[0] == "false")
	if exists && fields[1] != hash {
		runtools.RunGetOutput(logger, []string{"docker", "rm", "-f", name}, "", regexp.MustCompile("No such"), false, env, runtools.COMMAND_TIMEOUT)
		exists = false
	}

	if !exists {
		args := []string{"docker", "run", "-d", "--name", name,
			"--restart", "unless-stopped",
			"--label", "anydbver.config=" + hash,
			"-v", rpmCacheVolume(logger) + ":/var/spool/squid",
			// The config travels in the environment, not as a mounted file:
			// the anydbver data directory is owned by root on many hosts.
			"-e", "ANYDBVER_SQUID_CONF=" + rpmCacheConfig,
			"--entrypoint", "bash",
			rpmCacheImage,
			"-c", `printf "%s" "$ANYDBVER_SQUID_CONF" > /etc/squid/squid.conf && exec entrypoint.sh -f /etc/squid/squid.conf -NYC`,
		}
		// Two deploys starting at once race for the name: the loser uses the
		// winner's container.
		if _, err := runtools.RunGetOutput(logger, args, "", regexp.MustCompile("is already in use"), false, env, 300); err != nil {
			logger.Printf("Warning: package cache disabled, can't start it: %v\n", err)
			return ""
		}
	} else if fields[0] == "false" {
		runtools.RunGetOutput(logger, []string{"docker", "start", name}, "", regexp.MustCompile("ignore this"), false, env, runtools.COMMAND_TIMEOUT)
	}

	args := []string{"docker", "network", "connect", "--alias", rpmCacheAlias, getNetworkName(logger, namespace), name}
	if _, err := runtools.RunGetOutput(logger, args, "", regexp.MustCompile("already exists"), false, env, runtools.COMMAND_TIMEOUT); err != nil {
		logger.Printf("Warning: package cache not used, can't connect it to the namespace network: %v\n", err)
		return ""
	}
	return rpmCacheURL
}

// disconnectRpmCache takes the cache off the namespace network, so destroy
// and list never see it as one of the namespace's containers.
func disconnectRpmCache(logger *log.Logger, namespace string) {
	args := []string{"docker", "network", "disconnect", "-f", getNetworkName(logger, namespace), rpmCacheName(logger)}
	runtools.RunGetOutput(logger, args, "", regexp.MustCompile(".*"), false, map[string]string{}, runtools.COMMAND_TIMEOUT)
}

func removeRpmCache(logger *log.Logger) {
	env := map[string]string{}
	runtools.RunGetOutput(logger, []string{"docker", "rm", "-f", rpmCacheName(logger)}, "", regexp.MustCompile("No such"), false, env, runtools.COMMAND_TIMEOUT)
	runtools.RunGetOutput(logger, []string{"docker", "volume", "rm", rpmCacheVolume(logger)}, "", regexp.MustCompile("No such|no such"), false, env, runtools.COMMAND_TIMEOUT)
	logger.Printf("Removed the package download cache %s\n", rpmCacheName(logger))
}
