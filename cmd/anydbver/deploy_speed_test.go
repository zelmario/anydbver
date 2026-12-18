package main

import (
	"strings"
	"testing"
)

// The proxy scripts travel inside single quotes in the ansible command line.
func TestRpmCacheScriptsHaveNoSingleQuotes(t *testing.T) {
	for name, script := range map[string]string{"set": rpmCacheSetScript, "unset": rpmCacheUnsetScript} {
		if strings.Contains(script, "'") {
			t.Errorf("%s script contains a single quote: %s", name, script)
		}
		if !strings.Contains(script, rpmCacheURL) {
			t.Errorf("%s script does not mention %s", name, rpmCacheURL)
		}
	}
	// sed -i would turn the /etc/yum.conf symlink into a copy.
	if !strings.Contains(rpmCacheUnsetScript, "[ ! -L $f ]") {
		t.Errorf("unset script edits symlinks: %s", rpmCacheUnsetScript)
	}
}

func TestDnfSeedScript(t *testing.T) {
	s := dnfSeedScript("el9-aarch64")
	// The node images have no find(1).
	if strings.Contains(s, "find ") {
		t.Errorf("seed script uses find: %s", s)
	}
	for _, want := range []string{
		"mv -T el9-aarch64.link.",       // atomic switch of the symlink
		"touch \"$new\"/.anydbver-seed", // stamp written before the switch
		"el9-aarch64.legacy.",           // pre-symlink seeds are moved aside
	} {
		if !strings.Contains(s, want) {
			t.Errorf("seed script lacks %q:\n%s", want, s)
		}
	}
	if strings.Index(s, "touch \"$new\"") > strings.Index(s, "mv -T") {
		t.Errorf("stamp must exist before the seed is published:\n%s", s)
	}
}

func TestCacheImageKeywordsAreDatabaseServers(t *testing.T) {
	for _, kw := range []string{"pmm-client", "percona-proxysql", "haproxy-galera", "percona-backup-mongodb", "pgbouncer", "minio"} {
		if cacheImageKeywords[kw] {
			t.Errorf("%s configures itself outside install_only and must not be cached", kw)
		}
	}
}
