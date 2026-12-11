package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// versionSource describes one deployable software and where its versions live.
// Loaded from the version_sources table (see anydbver_version.sql) so new
// software shows up in `anydbver versions` without code changes.
type versionSource struct {
	Keyword     string
	DisplayName string
	SourceTable string
	Program     string // general_version.program / k8s_operators_version.name filter; "" otherwise
	StripBuild  bool   // group to upstream version (drop the -build suffix) when true
	OrderNo     int
}

// allowedVersionTables guards the table name we interpolate into queries.
// source_table comes from our own DB, but we still whitelist to be safe.
var allowedVersionTables = map[string]bool{
	"postgresql_version":             true,
	"percona_postgresql_version":     true,
	"percona_server_version":         true,
	"mysql_server_version":           true,
	"mariadb_version":                true,
	"percona_xtradb_cluster_version": true,
	"mydb_version":                   true,
	"percona_server_mongodb_version": true,
	"mongodb_version":                true,
	"clickhouse_version":             true,
	"percona_xtrabackup_version":     true,
	"percona_backup_mongodb_version": true,
	"general_version":                true,
	"k8s_operators_version":          true,
	"docker_hub":                     true, // not a table: tags fetched from Docker Hub (program = repo)
}

func loadVersionSources(dbFile string) ([]versionSource, error) {
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	rows, err := db.Query(`SELECT keyword, display_name, source_table, program, strip_build, orderno
		FROM version_sources ORDER BY orderno`)
	if err != nil {
		return nil, fmt.Errorf("failed to query version_sources: %w", err)
	}
	defer rows.Close()

	var out []versionSource
	for rows.Next() {
		var s versionSource
		var strip int
		if err := rows.Scan(&s.Keyword, &s.DisplayName, &s.SourceTable, &s.Program, &strip, &s.OrderNo); err != nil {
			return nil, fmt.Errorf("failed to scan version_sources row: %w", err)
		}
		s.StripBuild = strip != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

// versionRow is one (version, os, arch) availability tuple. os/arch are "" for
// sources that have no such columns (k8s_operators_version).
type versionRow struct {
	version string
	os      string
	arch    string
}

func queryVersionRows(dbFile string, s versionSource) ([]versionRow, error) {
	if !allowedVersionTables[s.SourceTable] {
		return nil, fmt.Errorf("unknown version source table %q", s.SourceTable)
	}
	if s.SourceTable == "docker_hub" {
		return fetchDockerHubTags(s.Program)
	}

	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	var query string
	var qargs []interface{}
	switch s.SourceTable {
	case "k8s_operators_version":
		query = `SELECT version, '', '' FROM k8s_operators_version WHERE name = ?`
		qargs = append(qargs, s.Program)
	case "general_version":
		query = `SELECT version, os, arch FROM general_version WHERE program = ?`
		qargs = append(qargs, s.Program)
	default:
		query = `SELECT version, os, arch FROM ` + s.SourceTable
	}

	rows, err := db.Query(query, qargs...)
	if err != nil {
		return nil, fmt.Errorf("failed to query %s: %w", s.SourceTable, err)
	}
	defer rows.Close()

	var out []versionRow
	for rows.Next() {
		var r versionRow
		if err := rows.Scan(&r.version, &r.os, &r.arch); err != nil {
			return nil, fmt.Errorf("failed to scan version row: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// fetchDockerHubTags lists version-like tags for a Docker Hub repo (e.g.
// percona/pmm-server), which has no entries in the version DB. Network is
// required; callers treat an error as "unavailable" rather than fatal.
func fetchDockerHubTags(repo string) ([]versionRow, error) {
	client := &http.Client{Timeout: 8 * time.Second}
	url := fmt.Sprintf("https://hub.docker.com/v2/repositories/%s/tags/?page_size=100&ordering=last_updated", repo)

	var out []versionRow
	for page := 0; page < 4 && url != ""; page++ { // cap pages so we never hang on huge repos
		resp, err := client.Get(url)
		if err != nil {
			return nil, fmt.Errorf("docker hub unreachable: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("docker hub returned %s for %s", resp.Status, repo)
		}
		var body struct {
			Next    string `json:"next"`
			Results []struct {
				Name   string `json:"name"`
				Images []struct {
					Architecture string `json:"architecture"`
				} `json:"images"`
			} `json:"results"`
		}
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("docker hub response parse failed: %w", err)
		}
		for _, t := range body.Results {
			if t.Name == "" || t.Name[0] < '0' || t.Name[0] > '9' {
				continue // skip non-version tags (latest, dev-latest, ...)
			}
			added := false
			for _, img := range t.Images {
				arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[img.Architecture]
				if arch == "" {
					continue
				}
				out = append(out, versionRow{version: t.Name, arch: arch})
				added = true
			}
			if !added {
				out = append(out, versionRow{version: t.Name})
			}
		}
		url = body.Next
	}
	return out, nil
}

func cleanVersion(v string, strip bool) string {
	if !strip {
		return v
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		return v[:i]
	}
	return v
}

// majorOf returns the leading numeric run of a version ("18.4"->"18",
// "9.6.24"->"9", "18~rc1"->"18"). Falls back to the whole string when it does
// not start with a digit (e.g. operator tag "main").
func majorOf(v string) string {
	i := 0
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		i++
	}
	if i == 0 {
		return v
	}
	return v[:i]
}

// distinctVersions returns the deduped (and optionally build-stripped) versions
// for a source, filtered by os/arch, sorted newest-first.
func distinctVersions(rows []versionRow, s versionSource, osFilter, archFilter string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range rows {
		if osFilter != "" && r.os != "" && r.os != osFilter {
			continue
		}
		if archFilter != "" && r.arch != "" && r.arch != archFilter {
			continue
		}
		v := cleanVersion(r.version, s.StripBuild)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return releaseLess(out[j], out[i]) }) // newest first
	return out
}

// latestPerMajor keeps only the newest version within each major series,
// preserving the newest-first ordering of the input.
func latestPerMajor(versions []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range versions { // input already newest-first
		m := majorOf(v)
		if seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, v)
	}
	return out
}

func runVersions(logger *log.Logger, dbFile string, args []string,
	osFilter, archFilter string, latest, all, asJSON bool) {

	sources, err := loadVersionSources(dbFile)
	if err != nil {
		logger.Println("Error reading version sources:", err)
		return
	}
	if len(sources) == 0 {
		logger.Println("No version sources found. Try: anydbver update")
		return
	}

	// Detail view for a single software.
	if len(args) >= 1 {
		want := strings.ToLower(args[0])
		var match *versionSource
		for i := range sources {
			if strings.ToLower(sources[i].Keyword) == want {
				match = &sources[i]
				break
			}
		}
		if match == nil { // be forgiving: substring match on keyword or display name
			for i := range sources {
				if strings.Contains(strings.ToLower(sources[i].Keyword), want) ||
					strings.Contains(strings.ToLower(sources[i].DisplayName), want) {
					match = &sources[i]
					break
				}
			}
		}
		if match == nil {
			logger.Printf("Unknown software %q. Run 'anydbver versions' to see available keywords.\n", args[0])
			return
		}
		printVersionDetail(logger, dbFile, *match, osFilter, archFilter, latest, all, asJSON)
		return
	}

	// Overview of everything.
	printVersionOverview(logger, dbFile, sources, osFilter, archFilter, asJSON)
}

func printVersionOverview(logger *log.Logger, dbFile string, sources []versionSource,
	osFilter, archFilter string, asJSON bool) {

	type overviewItem struct {
		Keyword     string `json:"keyword"`
		DisplayName string `json:"display_name"`
		Count       int    `json:"count"`
		Latest      string `json:"latest"`
	}
	var items []overviewItem
	for _, s := range sources {
		rows, err := queryVersionRows(dbFile, s)
		if err != nil {
			// Don't drop the row (e.g. Docker Hub offline) — show it as unavailable.
			items = append(items, overviewItem{s.Keyword, s.DisplayName, 0, "(unavailable)"})
			continue
		}
		vers := distinctVersions(rows, s, osFilter, archFilter)
		latest := ""
		if len(vers) > 0 {
			latest = vers[0]
		}
		items = append(items, overviewItem{s.Keyword, s.DisplayName, len(vers), latest})
	}

	if asJSON {
		b, _ := json.MarshalIndent(items, "", "  ")
		fmt.Println(string(b))
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "SOFTWARE\tKEYWORD\tVERSIONS\tLATEST")
	for _, it := range items {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", it.DisplayName, it.Keyword, it.Count, it.Latest)
	}
	w.Flush()
	fmt.Println("\nRun 'anydbver versions <keyword>' for the full list (e.g. anydbver versions pg).")
}

func printVersionDetail(logger *log.Logger, dbFile string, s versionSource,
	osFilter, archFilter string, latest, all, asJSON bool) {

	rows, err := queryVersionRows(dbFile, s)
	if err != nil {
		logger.Println("Error:", err)
		return
	}

	// --all: raw version strings with their os/arch availability.
	if all {
		printVersionAll(s, rows, osFilter, archFilter, asJSON)
		return
	}

	vers := distinctVersions(rows, s, osFilter, archFilter)
	if latest {
		vers = latestPerMajor(vers)
	}

	if asJSON {
		out := struct {
			Keyword     string   `json:"keyword"`
			DisplayName string   `json:"display_name"`
			Versions    []string `json:"versions"`
		}{s.Keyword, s.DisplayName, vers}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		return
	}

	filterNote := ""
	if osFilter != "" {
		filterNote += " os=" + osFilter
	}
	if archFilter != "" {
		filterNote += " arch=" + archFilter
	}
	fmt.Printf("%s (%s) — %d versions%s\n", s.DisplayName, s.Keyword, len(vers), filterNote)
	if len(vers) == 0 {
		return
	}

	if s.StripBuild {
		// Group by major series, one line each.
		var majors []string
		byMajor := map[string][]string{}
		for _, v := range vers {
			m := majorOf(v)
			if _, ok := byMajor[m]; !ok {
				majors = append(majors, m)
			}
			byMajor[m] = append(byMajor[m], v)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		for _, m := range majors {
			fmt.Fprintf(w, "  %s\t%s\n", m, strings.Join(byMajor[m], "  "))
		}
		w.Flush()
		if s.SourceTable == "docker_hub" {
			fmt.Printf("\ntip: deploy with  %s:%s  (image tag pulled from Docker Hub: %s)\n",
				s.Keyword, majorOf(vers[0]), s.Program)
		} else {
			fmt.Printf("\ntip: deploy with  %s:%s  (anydbver picks the newest build for your OS/arch)\n",
				s.Keyword, majorOf(vers[0]))
		}
	} else {
		for _, v := range vers {
			fmt.Printf("  %s\n", v)
		}
		fmt.Printf("\ntip: deploy with  %s:%s\n", s.Keyword, vers[0])
	}
}

func printVersionAll(s versionSource, rows []versionRow, osFilter, archFilter string, asJSON bool) {
	// version -> set of "os/arch"
	platforms := map[string]map[string]bool{}
	var order []string
	for _, r := range rows {
		if osFilter != "" && r.os != "" && r.os != osFilter {
			continue
		}
		if archFilter != "" && r.arch != "" && r.arch != archFilter {
			continue
		}
		if _, ok := platforms[r.version]; !ok {
			platforms[r.version] = map[string]bool{}
			order = append(order, r.version)
		}
		p := strings.TrimSuffix(r.os+"/"+r.arch, "/")
		if p != "" {
			platforms[r.version][p] = true
		}
	}
	sort.Slice(order, func(i, j int) bool { return versionLess(order[j], order[i]) })

	if asJSON {
		type item struct {
			Version   string   `json:"version"`
			Platforms []string `json:"platforms"`
		}
		var items []item
		for _, v := range order {
			items = append(items, item{v, sortedKeys(platforms[v])})
		}
		b, _ := json.MarshalIndent(items, "", "  ")
		fmt.Println(string(b))
		return
	}

	fmt.Printf("%s (%s) — %d package versions\n", s.DisplayName, s.Keyword, len(order))
	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	for _, v := range order {
		fmt.Fprintf(w, "  %s\t%s\n", v, strings.Join(sortedKeys(platforms[v]), ", "))
	}
	w.Flush()
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// packageArch is the arch the version database uses for the machine anydbver
// runs on. Containers share the host kernel, so an Apple Silicon Mac can only
// install aarch64 packages.
func packageArch() string {
	if runtime.GOARCH == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

// versionAvailability reports whether a requested version prefix matches
// anything in the source's table, and whether it matches for this machine's
// architecture. Sources whose versions are fetched from the network
// (docker_hub) are treated as existing: a deploy should not depend on a remote
// lookup succeeding.
func versionAvailability(dbFile string, s versionSource, version string) (exists bool, forArch bool, err error) {
	if s.SourceTable == "docker_hub" || !allowedVersionTables[s.SourceTable] {
		return true, true, nil
	}
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		return true, true, err
	}
	defer db.Close()

	var where string
	var qargs []interface{}
	switch s.SourceTable {
	case "k8s_operators_version":
		where = `name = ? AND version LIKE ?`
		qargs = append(qargs, s.Program, version+"%")
	case "general_version":
		where = `program = ? AND version LIKE ?`
		qargs = append(qargs, s.Program, version+"%")
	default:
		where = `version LIKE ?`
		qargs = append(qargs, version+"%")
	}

	var found int
	err = db.QueryRow(`SELECT 1 FROM `+s.SourceTable+` WHERE `+where+` LIMIT 1`, qargs...).Scan(&found)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		return true, true, err
	}

	// A table without an arch column is arch-agnostic, and so is a row that
	// leaves the column empty.
	if !tableHasColumn(db, s.SourceTable, "arch") {
		return true, true, nil
	}
	archArgs := append(append([]interface{}{}, qargs...), packageArch())
	err = db.QueryRow(`SELECT 1 FROM `+s.SourceTable+` WHERE `+where+
		` AND (arch = ? OR arch = '' OR arch IS NULL) LIMIT 1`, archArgs...).Scan(&found)
	if err == sql.ErrNoRows {
		return true, false, nil
	}
	if err != nil {
		return true, true, err
	}
	return true, true, nil
}

// tableHasColumn reports whether table has the named column. The table name is
// whitelisted by allowedVersionTables before it gets here.
func tableHasColumn(db *sql.DB, table string, column string) bool {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt interface{}
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false
		}
		if name == column {
			return true
		}
	}
	return false
}

// knownVersionsFor returns the newest few versions of a software, for telling
// the user what they could have asked for instead.
func knownVersionsFor(dbFile string, s versionSource, limit int) []string {
	return knownVersionsForArch(dbFile, s, "", limit)
}

// knownVersionsForArch is knownVersionsFor limited to the versions this machine
// can actually install.
func knownVersionsForArch(dbFile string, s versionSource, arch string, limit int) []string {
	rows, err := queryVersionRows(dbFile, s)
	if err != nil {
		return nil
	}
	all := distinctVersions(rows, s, "", arch)
	if len(all) > limit {
		all = all[:limit]
	}
	return all
}

// canonicalDeployOS maps an os: keyword value to the os column of the version
// tables. It returns "" for an OS the tables don't track (SLES), which skips
// the per-OS check.
func canonicalDeployOS(osName string) string {
	switch strings.ToLower(osName) {
	case "", "el8":
		return "el8"
	case "el7", "el9", "el10", "focal", "jammy", "noble", "bookworm":
		return strings.ToLower(osName)
	case "20.04", "ubuntu-20.04", "ubuntu20.04":
		return "focal"
	case "22.04", "ubuntu-22.04", "ubuntu22.04":
		return "jammy"
	case "24.04", "ubuntu-24.04", "ubuntu24.04":
		return "noble"
	case "debian-12":
		return "bookworm"
	}
	return ""
}

// osesForVersion lists the OSes that have a build of version for arch, so a
// deploy can say where the version is available instead of failing inside a
// role. Rows with an empty os or arch count for every OS or arch.
func osesForVersion(dbFile string, s versionSource, version string, arch string) []string {
	rows, err := queryVersionRows(dbFile, s)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.version, version) {
			continue
		}
		if r.arch != "" && arch != "" && r.arch != arch {
			continue
		}
		if r.os == "" {
			seen["*"] = true
			continue
		}
		seen[r.os] = true
	}
	return sortedKeys(seen)
}

// suggestDeployOS picks the OS to suggest from the ones that have a version,
// closest to the el8 default first.
func suggestDeployOS(oses []string) string {
	for _, preferred := range []string{"el9", "el10", "el8", "noble", "jammy", "bookworm", "focal", "el7"} {
		for _, o := range oses {
			if o == preferred {
				return o
			}
		}
	}
	return oses[0]
}

// releaseLess orders full releases: by version, then by the build suffix, so
// 3.2.6-10 < 3.2.6-22 and 2.7.3-1.1 < 2.7.3-1.2. versionLess alone treats
// builds of one version as equal, which left them in table order (#16).
func releaseLess(a, b string) bool {
	if versionLess(a, b) {
		return true
	}
	if versionLess(b, a) {
		return false
	}
	build := func(s string) []int {
		i := strings.IndexAny(s, "-+")
		if i < 0 {
			return nil
		}
		var nums []int
		for _, p := range strings.FieldsFunc(s[i+1:], func(r rune) bool { return r == '.' || r == '-' }) {
			n, _ := strconv.Atoi(p)
			nums = append(nums, n)
		}
		return nums
	}
	ab, bb := build(a), build(b)
	for i := 0; i < len(ab) || i < len(bb); i++ {
		var x, y int
		if i < len(ab) {
			x = ab[i]
		}
		if i < len(bb) {
			y = bb[i]
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// releaseOnlyPrograms are keywords whose role builds the package name from the
// version as written, so a major ("percona-proxysql:2") became the package
// "proxysql2-2.el8" (#16). Database keywords resolve a prefix in the role with
// a LIKE lookup, these don't.
var releaseOnlyPrograms = map[string]string{
	"percona-proxysql":     "percona-proxysql",
	"percona-orchestrator": "percona-orchestrator",
}

// resolveReleasePrefixes rewrites "percona-proxysql:2" to the newest 2.x
// release for the node's OS and arch. A full release is kept as written.
func resolveReleasePrefixes(logger *log.Logger, dbFile string, args []string) []string {
	nodeOS := map[string]string{}
	node := "node0"
	for _, arg := range args {
		if strings.HasPrefix(arg, "node") {
			node = arg
		} else if strings.HasPrefix(arg, "os:") {
			nodeOS[node] = strings.TrimPrefix(arg, "os:")
		}
	}
	out := make([]string, len(args))
	copy(out, args)
	node = "node0"
	for i, arg := range args {
		if strings.HasPrefix(arg, "node") {
			node = arg
			continue
		}
		keyword := ParseDeploymentKeyword(logger, arg)
		program, ok := releaseOnlyPrograms[keyword.Cmd]
		version := keyword.Args["version"]
		if !ok || version == "" || version == "latest" {
			continue
		}
		rows, err := queryVersionRows(dbFile, versionSource{SourceTable: "general_version", Program: program})
		if err != nil {
			continue
		}
		osName := canonicalDeployOS(nodeOS[node])
		best := ""
		for _, r := range rows {
			if r.version == version {
				best = ""
				break
			}
			if !strings.HasPrefix(r.version, version+".") && !strings.HasPrefix(r.version, version+"-") {
				continue
			}
			if osName != "" && r.os != "" && r.os != osName {
				continue
			}
			if r.arch != "" && r.arch != packageArch() {
				continue
			}
			if best == "" || releaseLess(best, r.version) {
				best = r.version
			}
		}
		if best == "" {
			continue
		}
		parts := strings.SplitN(arg, ":", 2)
		rest := strings.SplitN(parts[1], ",", 2)
		rest[0] = best
		out[i] = parts[0] + ":" + strings.Join(rest, ",")
		logger.Printf("%s %s resolves to %s", keyword.Cmd, version, best)
	}
	return out
}

// resolveUnpinnedForOS pins the version of a keyword deployed without one when
// its default series has no packages for the node OS. PostgreSQL 19 is a GA
// series, but PGDG ships no el8 build, so a plain "pg" on the default el8 node
// failed inside the role. It now gets the newest lts or ga series that the node
// OS has. A default that the OS has is left alone.
func resolveUnpinnedForOS(logger *log.Logger, dbFile string, args []string) []string {
	sources, err := loadVersionSources(dbFile)
	if err != nil {
		return args
	}
	byCmd := map[string]versionSource{}
	for _, source := range sources {
		byCmd[source.Keyword] = source
		if canonical, err := ResolveAlias("keyword_aliases", dbFile, source.Keyword); err == nil {
			byCmd[canonical] = source
		}
	}
	nodeOS := map[string]string{}
	node := "node0"
	for _, arg := range args {
		if strings.HasPrefix(arg, "node") {
			node = arg
		} else if strings.HasPrefix(arg, "os:") {
			nodeOS[node] = strings.TrimPrefix(arg, "os:")
		}
	}
	out := make([]string, len(args))
	copy(out, args)
	node = "node0"
	for i, arg := range args {
		if strings.HasPrefix(arg, "node") {
			node = arg
			continue
		}
		keyword := ParseDeploymentKeyword(logger, arg)
		version, pinned := keyword.Args["version"]
		if pinned && version != "latest" {
			continue
		}
		if _, isDockerImage := keyword.Args["docker-image"]; isDockerImage {
			continue
		}
		source, ok := byCmd[keyword.Cmd]
		osName := canonicalDeployOS(nodeOS[node])
		if !ok || osName == "" || source.SourceTable == "general_version" || source.SourceTable == "k8s_operators_version" {
			continue
		}
		series, statuses := seriesByStatus(dbFile, keyword.Cmd)
		def := newestSeries(series["lts"])
		if def == "" {
			def = newestSeries(series["ga"])
		}
		if def == "" || availableOn(dbFile, source, def, osName) {
			continue
		}
		best, bestStatus := "", ""
		for _, status := range []string{"lts", "ga"} {
			for _, s := range series[status] {
				if availableOn(dbFile, source, s, osName) && (best == "" || versionLess(best, s)) {
					best, bestStatus = s, statuses[status]
				}
			}
			if best != "" {
				break
			}
		}
		if best == "" {
			continue
		}
		out[i] = pinKeywordVersion(arg, best)
		logger.Printf("%s: no version given, deploying %s (newest %s series on %s, %s has no %s build)", keyword.Cmd, best, bestStatus, osName, def, osName)
	}
	return out
}

// newestSeries is the highest series in list, the same pick defaultSeries makes.
func newestSeries(list []string) string {
	best := ""
	for _, s := range list {
		if best == "" || versionLess(best, s) {
			best = s
		}
	}
	return best
}

func availableOn(dbFile string, source versionSource, series string, osName string) bool {
	oses := osesForVersion(dbFile, source, series+".", packageArch())
	if len(oses) == 0 {
		oses = osesForVersion(dbFile, source, series, packageArch())
	}
	return slices.Contains(oses, osName) || slices.Contains(oses, "*")
}

// seriesByStatus returns the lts and ga series of a keyword from version_series.
func seriesByStatus(dbFile string, cmd string) (map[string][]string, map[string]string) {
	out := map[string][]string{}
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		return out, nil
	}
	defer db.Close()
	rows, err := db.Query(`select series, status from version_series where keyword = ? and status in ('lts', 'ga')`, cmd)
	if err != nil {
		return out, nil
	}
	defer rows.Close()
	for rows.Next() {
		var s, status string
		if rows.Scan(&s, &status) == nil {
			out[status] = append(out[status], s)
		}
	}
	return out, map[string]string{"lts": "LTS", "ga": "GA"}
}

// pinKeywordVersion puts version first in a keyword: "pg" -> "pg:18",
// "pg:clustercheck" -> "pg:18,clustercheck", "pg:latest,x" -> "pg:18,x".
func pinKeywordVersion(arg string, version string) string {
	parts := strings.SplitN(arg, ":", 2)
	if len(parts) == 1 || parts[1] == "" {
		return parts[0] + ":" + version
	}
	rest := strings.SplitN(parts[1], ",", 2)
	if rest[0] == "latest" {
		rest[0] = version
		return parts[0] + ":" + strings.Join(rest, ",")
	}
	return parts[0] + ":" + version + "," + parts[1]
}
