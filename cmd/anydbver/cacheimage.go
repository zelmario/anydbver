package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	anydbver_common "github.com/zelmario/anydbver/pkg/common"
	"github.com/zelmario/anydbver/pkg/runtools"
)

// Installing the database packages is the slowest part of a deploy: about
// 4 minutes per node on a 3-node cluster, mostly unpacking xz RPMs. A cache
// image is the node image with those packages already installed, so a repeat
// deploy of the same software skips the install.
//
// No deploy waits for one. A deploy uses a cache image when it exists and
// otherwise installs as usual. After a successful deploy, anydbver builds the
// missing images in a detached background process: a throwaway node from the
// regular node image runs the playbook with install_only, and the result is
// committed. The image key covers the OS, node image, ansible image version,
// version database and keywords, so an anydbver release or "anydbver update"
// starts fresh images.
//
// Only database server keywords are cached: their roles install everything
// before the install_only split and configure everything after it. A node
// with any other keyword installs from scratch. Set
// ANYDBVER_NO_CACHE_IMAGES=1 to turn this off; "anydbver destroy
// --remove-cache" removes the images.

var cacheImageKeywords = map[string]bool{
	"percona-server":         true,
	"percona-xtradb-cluster": true,
	"mysql":                  true,
	"mariadb":                true,
	"percona-server-mongodb": true,
	"mongodb":                true,
	"percona-postgresql":     true,
	"postgresql":             true,
	"patroni":                true,
}

// Inventory values that differ between nodes of the same cluster but don't
// change what gets installed.
var cacheImageVolatileKeys = []string{
	"extra_cluster_name", "extra_db_password", "extra_db_user", "extra_master_ip",
	"extra_start_db", "extra_mongo_replicaset", "extra_mongo_shardsrv",
	"extra_mongo_configsrv", "extra_mongos_shard", "extra_mongos_cfg",
}

const (
	cacheImagesKept   = 12
	cacheBuildRetryIn = 24 * time.Hour
)

type cacheImageSpec struct {
	OS    string   `json:"os"`
	Args  []string `json:"args"`
	Image string   `json:"image"`
}

var (
	pendingCacheImagesMu sync.Mutex
	pendingCacheImages   []cacheImageSpec
	versionDBHash        string
)

func cacheImagesEnabled() bool {
	return os.Getenv("ANYDBVER_NO_CACHE_IMAGES") == ""
}

func cacheImageRepo(logger *log.Logger) string {
	return strings.ReplaceAll(anydbver_common.GetUser(logger), ".", "-") + "/anydbver-cache"
}

func cacheBuildDir(logger *log.Logger) string {
	return filepath.Join(anydbver_common.GetCacheDirectory(logger), "cache-build")
}

func versionDatabaseHash(logger *log.Logger) string {
	if versionDBHash == "" {
		data, err := os.ReadFile(anydbver_common.GetDatabasePath(logger))
		if err != nil {
			return ""
		}
		h := sha256.Sum256(data)
		versionDBHash = hex.EncodeToString(h[:])
	}
	return versionDBHash
}

// cacheInventoryArgs is the inventory part of a cache image build, and the
// basis of its key. Masters are dropped: an install-only node has none.
func cacheInventoryArgs(logger *log.Logger, deployArgs []string) (string, bool) {
	quiet := log.New(io.Discard, "", 0)
	result := ""
	for _, arg := range deployArgs {
		kw := ParseDeploymentKeyword(quiet, arg)
		if !cacheImageKeywords[kw.Cmd] {
			return "", false
		}
		if _, ok := kw.Args["docker-image"]; ok {
			return "", false
		}
		delete(kw.Args, "master")
		resolveUnpinnedVersion(quiet, "ansible_arguments", kw)
		part, err := ExecuteQueries(anydbver_common.GetDatabasePath(logger), "ansible_arguments", kw.Cmd, kw.Args)
		if err != nil {
			return "", false
		}
		result += " " + strings.TrimSpace(part)
	}
	return strings.TrimSpace(result), result != ""
}

// cacheImageFor returns the cache image name for a node, and false when the
// node's software is not cacheable.
func cacheImageFor(logger *log.Logger, osver string, deployArgs []string) (string, bool) {
	if !cacheImagesEnabled() || len(deployArgs) == 0 {
		return "", false
	}
	inv, ok := cacheInventoryArgs(logger, deployArgs)
	if !ok {
		return "", false
	}
	for _, key := range cacheImageVolatileKeys {
		inv = regexp.MustCompile(`\s*`+regexp.QuoteMeta(key)+`='[^']*'`).ReplaceAllString(inv, "")
	}
	user := anydbver_common.GetUser(logger)
	h := sha256.Sum256([]byte(strings.Join([]string{
		osver,
		anydbver_common.GetDockerImageName(osver, user),
		anydbver_common.GetDockerImageName("ansible", user),
		versionDatabaseHash(logger),
		strings.TrimSpace(inv),
	}, "\n")))
	return cacheImageRepo(logger) + ":" + hex.EncodeToString(h[:])[:32], true
}

func dockerImageExists(logger *log.Logger, image string) bool {
	out, err := runtools.RunGetOutput(logger, []string{"docker", "images", "-q", image}, "", nil, false, map[string]string{}, runtools.COMMAND_TIMEOUT)
	return err == nil && strings.TrimSpace(out) != ""
}

// nodeImage picks the image for a new node: its cache image when there is
// one, otherwise the regular node image, queueing a cache image build.
func nodeImage(logger *log.Logger, config ContainerConfig) string {
	user := anydbver_common.GetUser(logger)
	image := anydbver_common.GetDockerImageName(config.OSVersion, user)
	if config.Provider != "docker" {
		return image
	}
	cache, ok := cacheImageFor(logger, config.OSVersion, config.DeployArgs)
	if !ok {
		return image
	}
	if dockerImageExists(logger, cache) {
		logger.Printf("Using cache image %s for %v: its packages are already installed\n", cache, config.DeployArgs)
		return cache
	}
	pendingCacheImagesMu.Lock()
	pendingCacheImages = append(pendingCacheImages, cacheImageSpec{OS: config.OSVersion, Args: config.DeployArgs, Image: cache})
	pendingCacheImagesMu.Unlock()
	return image
}

// startCacheImageBuilds runs after a successful deploy. It starts one
// detached anydbver process that builds the queued images one at a time, so
// the next deploy of the same software skips the package install.
func startCacheImageBuilds(logger *log.Logger) {
	pendingCacheImagesMu.Lock()
	specs := []cacheImageSpec{}
	seen := map[string]bool{}
	for _, s := range pendingCacheImages {
		if !seen[s.Image] {
			seen[s.Image] = true
			specs = append(specs, s)
		}
	}
	pendingCacheImages = nil
	pendingCacheImagesMu.Unlock()
	if len(specs) == 0 {
		return
	}

	exe, err := os.Executable()
	if err != nil {
		return
	}
	data, _ := json.Marshal(specs)
	os.MkdirAll(cacheBuildDir(logger), 0755)
	logFile := filepath.Join(cacheBuildDir(logger), "build.log")
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	cmd := exec.Command(exe, "cache-build", base64.StdEncoding.EncodeToString(data))
	cmd.Stdout = f
	cmd.Stderr = f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		logger.Printf("Warning: could not start the cache image build: %v\n", err)
		return
	}
	cmd.Process.Release()
	fmt.Printf("Building %d cache image(s) in the background, so the next deploy of this software skips the package install (log: %s)\n", len(specs), logFile)
}

// runCacheBuilds is the hidden "cache-build" command.
func runCacheBuilds(logger *log.Logger, encoded string) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		logger.Fatalf("cache-build: bad argument: %v", err)
	}
	var specs []cacheImageSpec
	if err := json.Unmarshal(data, &specs); err != nil {
		logger.Fatalf("cache-build: bad argument: %v", err)
	}
	for _, spec := range specs {
		start := time.Now()
		logger.Printf("cache-build: %s for %s %v\n", spec.Image, spec.OS, spec.Args)
		if err := buildCacheImageFor(logger, spec); err != nil {
			logger.Printf("cache-build: %s failed after %s: %v\n", spec.Image, time.Since(start).Round(time.Second), err)
			continue
		}
		logger.Printf("cache-build: %s ready in %s\n", spec.Image, time.Since(start).Round(time.Second))
	}
	pruneCacheImages(logger)
}

func buildCacheImageFor(logger *log.Logger, spec cacheImageSpec) error {
	if dockerImageExists(logger, spec.Image) {
		return nil
	}
	tag := spec.Image[strings.LastIndex(spec.Image, ":")+1:]
	failed := filepath.Join(cacheBuildDir(logger), tag+".failed")
	if fi, err := os.Stat(failed); err == nil && time.Since(fi.ModTime()) < cacheBuildRetryIn {
		return fmt.Errorf("failed recently, not retrying before %s", fi.ModTime().Add(cacheBuildRetryIn).Format(time.RFC3339))
	}

	namespace := "cachebuild-" + tag[:12]
	env := map[string]string{}
	// Another builder already works on this image.
	if _, err := runtools.RunGetOutput(logger, []string{"docker", "network", "inspect", getNetworkName(logger, namespace)}, "", nil, false, env, runtools.COMMAND_TIMEOUT); err == nil {
		return fmt.Errorf("another build of this image is running")
	}
	defer deleteNamespace(logger, "docker", namespace)

	containers := []ContainerConfig{{Name: "node0", OSVersion: spec.OS, Privileged: true, Provider: "docker", Namespace: namespace}}
	seedDnfMetadata(logger, containers)()
	createNamespace(logger, containers, namespace)

	inv, ok := cacheInventoryArgs(logger, spec.Args)
	if !ok {
		return fmt.Errorf("keywords are not cacheable")
	}
	ip, err := getNodeIp("docker", logger, namespace, "node0")
	if err != nil {
		return err
	}
	host := anydbver_common.MakeContainerHostName(logger, namespace, "node0")
	line := host + " ansible_connection=ssh ansible_user=root ansible_ssh_private_key_file=secret/id_rsa ansible_host=" + ip +
		" ansible_python_interpreter=/usr/bin/python3 ansible_ssh_common_args='-o StrictHostKeyChecking=no ' " +
		inv + " extra_install_only='1'\n"
	invFile := anydbver_common.GetAnsibleInventory(logger, namespace)
	if err := os.WriteFile(invFile, []byte(quoteDecimalInventoryValues(line)), 0644); err != nil {
		return err
	}
	if err := runPlaybookErr(logger, namespace, invFile, false); err != nil {
		os.WriteFile(failed, []byte(err.Error()+"\n"), 0644)
		return err
	}

	// The dnf metadata in the image would be stale by the time it is used:
	// drop it, and the stamp, so the deploy copies the current seed. A node
	// gets its own machine-id on first boot.
	cleanup := `dnf clean all >/dev/null 2>&1 || yum clean all >/dev/null 2>&1 || apt-get clean >/dev/null 2>&1; ` +
		`rm -rf /var/cache/dnf/* /var/cache/dnf/.anydbver-seeded /var/lib/apt/lists/*; ` +
		`: > /etc/machine-id; true`
	if _, err := runtools.RunGetOutput(logger, []string{"docker", "exec", host, "bash", "-c", cleanup}, "", nil, false, env, 300); err != nil {
		return err
	}
	commit := []string{"docker", "commit", "-c", "LABEL anydbver.cache=1", host, spec.Image}
	if _, err := runtools.RunGetOutput(logger, commit, "", nil, false, env, 900); err != nil {
		os.WriteFile(failed, []byte(err.Error()+"\n"), 0644)
		return err
	}
	return nil
}

// pruneCacheImages keeps the newest cacheImagesKept images, about 1 GB each.
func pruneCacheImages(logger *log.Logger) {
	env := map[string]string{}
	out, err := runtools.RunGetOutput(logger, []string{"docker", "images", "--format", "{{.CreatedAt}}\t{{.Repository}}:{{.Tag}}", cacheImageRepo(logger)}, "", nil, false, env, runtools.COMMAND_TIMEOUT)
	if err != nil {
		return
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) <= cacheImagesKept {
		return
	}
	sort.Sort(sort.Reverse(sort.StringSlice(lines)))
	for _, l := range lines[cacheImagesKept:] {
		parts := strings.Split(l, "\t")
		if len(parts) == 2 {
			logger.Printf("cache-build: removing old cache image %s\n", parts[1])
			runtools.RunGetOutput(logger, []string{"docker", "rmi", parts[1]}, "", regexp.MustCompile(".*"), false, env, runtools.COMMAND_TIMEOUT)
		}
	}
}
