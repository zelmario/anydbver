package main

import (
	"io"
	"log"
	"slices"
	"testing"
)

// The tests that read versions use the repository's version DB.
const repoVersionDB = "../../anydbver_version.db"

func TestReleaseLess(t *testing.T) {
	ordered := []string{"2.6.3-1.1", "2.7.3-1.1", "2.7.3-1.2", "3.2.6-9", "3.2.6-10", "3.2.6-22"}
	for i := 0; i+1 < len(ordered); i++ {
		if !releaseLess(ordered[i], ordered[i+1]) || releaseLess(ordered[i+1], ordered[i]) {
			t.Errorf("want %s < %s", ordered[i], ordered[i+1])
		}
	}
}

func TestCanonicalDeployOS(t *testing.T) {
	cases := map[string]string{"": "el8", "el9": "el9", "22.04": "jammy", "ubuntu-24.04": "noble", "debian-12": "bookworm", "sles15": ""}
	for in, want := range cases {
		if got := canonicalDeployOS(in); got != want {
			t.Errorf("canonicalDeployOS(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOsesForVersion(t *testing.T) {
	pg := versionSource{Keyword: "pg", SourceTable: "postgresql_version"}
	oses := osesForVersion(repoVersionDB, pg, "19", "x86_64")
	if slices.Contains(oses, "el8") || !slices.Contains(oses, "el9") {
		t.Errorf("PG 19 must be on el9 and not el8, got %v", oses)
	}
	if oses := osesForVersion(repoVersionDB, pg, "17", "x86_64"); !slices.Contains(oses, "el8") || !slices.Contains(oses, "jammy") {
		t.Errorf("PG 17 must be on el8 and jammy, got %v", oses)
	}
	if got := suggestDeployOS([]string{"bookworm", "el10", "el9", "jammy"}); got != "el9" {
		t.Errorf("suggestDeployOS = %q, want el9", got)
	}
}

func TestResolveReleasePrefixes(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	in := []string{"ps:8.4", "node1", "percona-proxysql:2,master=node0", "node2", "percona-orchestrator:3.2.6-13,master=node0", "node3", "percona-orchestrator:3"}
	out := resolveReleasePrefixes(logger, repoVersionDB, in)
	if out[0] != "ps:8.4" {
		t.Errorf("database keywords must stay as written: %q", out[0])
	}
	if out[2] == in[2] || !slices.Contains([]string{"percona-proxysql:2.7.3-1.2,master=node0"}, out[2]) {
		t.Errorf("percona-proxysql:2 resolved to %q", out[2])
	}
	if out[4] != in[4] {
		t.Errorf("a full release must stay as written: %q", out[4])
	}
	if out[6] != "percona-orchestrator:3.2.6-22" {
		t.Errorf("percona-orchestrator:3 resolved to %q", out[6])
	}
}

func TestPinKeywordVersion(t *testing.T) {
	cases := map[string]string{
		"pg":                           "pg:18",
		"pg:":                          "pg:18",
		"pg:clustercheck":              "pg:18,clustercheck",
		"pg:latest":                    "pg:18",
		"pg:latest,clustercheck":       "pg:18,clustercheck",
		"pg:master=node1,clustercheck": "pg:18,master=node1,clustercheck",
	}
	for in, want := range cases {
		if got := pinKeywordVersion(in, "18"); got != want {
			t.Errorf("pinKeywordVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveUnpinnedForOS(t *testing.T) {
	db := repoVersionDB
	logger := log.New(io.Discard, "", 0)
	in := []string{"node0", "pg:clustercheck", "node1", "os:el9", "pg", "node2", "ppg", "node3", "pg:17"}
	got := resolveUnpinnedForOS(logger, db, in)
	want := []string{"node0", "pg:18,clustercheck", "node1", "os:el9", "pg", "node2", "ppg", "node3", "pg:17"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
