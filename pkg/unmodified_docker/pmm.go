package unmodifieddocker

import (
	"fmt"
	"log"
	"math"
	"regexp"
	"strconv"
	"strings"

	anydbver_common "github.com/zelmario/anydbver/pkg/common"
	"github.com/zelmario/anydbver/pkg/runtools"
)

func CreatePMMContainer(logger *log.Logger, namespace string, name string, cmd string, args map[string]string) {
	cmd_args := []string{
		"docker", "run",
		"--name", anydbver_common.MakeContainerHostName(logger, namespace, name),
		"-d",
		"--network", anydbver_common.MakeContainerHostName(logger, namespace, "anydbver"),
		"--hostname", anydbver_common.MakeContainerHostName(logger, namespace, name),
	}
	if mem, ok := args["memory"]; ok {
		cmd_args = append(cmd_args, "--memory="+mem)
	}
	cmd_args = anydbver_common.AppendCPUParams(cmd_args, args)

	pmmPort := "8443"
	if strings.HasPrefix(args["version"], "1.") || strings.HasPrefix(args["version"], "2.") {
		pmmPort = "443"
	}

	if _, ok := args["expose"]; ok {
		cmd_args = anydbver_common.AppendExposeParams(cmd_args, args)
	} else if port, ok := args["port"]; ok {
		cmd_args = append(cmd_args, "-p", port+":"+pmmPort)
	} else {
		cmd_args = append(cmd_args, "-p", ":"+pmmPort)
	}

	// PMM 3.11 turned on Grafana's password policy (12+ chars, upper case, a
	// symbol), so the grafana-cli reset below refuses our default password.
	// PMM_ADMIN_PASSWORD sets it at start without the policy; older images
	// ignore the variable and still get the reset.
	cmd_args = append(cmd_args, "-e", "PMM_ADMIN_PASSWORD="+anydbver_common.ANYDBVER_DEFAULT_PASSWORD)
	// Grafana restarts several times while PMM starts. Logins tried in that
	// window fail, and after 5 failures Grafana blocks the admin user for 5
	// minutes, so every pmm-client registration failed on PMM 3.12.0. This is
	// a test environment: turn the lockout off.
	cmd_args = append(cmd_args, "-e", "GF_SECURITY_DISABLE_BRUTE_FORCE_LOGIN_PROTECTION=true")

	// A floating tag (3, 3.11, latest) would run whatever the host pulled last
	// time: two hosts ran 3.9.1 and 3.10.0 the day 3.11.0 was current (#22).
	if pmmFloatingTag(args["version"]) {
		cmd_args = append(cmd_args, "--pull=always")
	}

	cmd_args = append(cmd_args, args["docker-image"]+":"+args["version"])

	env := map[string]string{}
	errMsg := "Error creating container"
	ignoreMsg := regexp.MustCompile("ignore this")
	runtools.RunFatal(logger, cmd_args, errMsg, ignoreMsg, true, env)

	// Wait for PMM to be ready without credentials, then check a real login.
	// A fixed 30s wait failed as soon as the container ran with a CPU limit and
	// started slower. Success is a real login, not grafana-cli's exit code: on
	// PMM 3.11 it printed a password policy error, the deploy went on, and
	// every pmm-client failed later with "Invalid username or password". The
	// loops end before runtools' 300s timeout, which is not fatal by itself.
	if runtools.RunFatal(logger, []string{
		"docker", "exec", anydbver_common.MakeContainerHostName(logger, namespace, name), "bash", "-c",
		fmt.Sprintf("for i in $(seq 60); do curl -skf -o /dev/null https://127.0.0.1:%[2]s/v1/server/readyz && break; sleep 3; done; "+
			"for i in $(seq 12); do "+
			"curl -skf -o /dev/null -u 'admin:%[1]s' https://127.0.0.1:%[2]s/graph/api/user && exit 0; "+
			"GF_AUTH_BASIC_PASSWORD_POLICY=false grafana-cli --config /etc/grafana/grafana.ini --homepath /usr/share/grafana --configOverrides cfg:default.paths.data=/srv/grafana admin reset-admin-password '%[1]s'; "+
			"sleep 5; done; echo 'admin login still fails' >&2; exit 1",
			anydbver_common.ANYDBVER_DEFAULT_PASSWORD, pmmPort),
	}, "Error changing password", ignoreMsg, true, env) != 0 {
		logger.Fatalf("PMM Server %s: the admin login did not work within 5 minutes", anydbver_common.MakeContainerHostName(logger, namespace, name))
	}

	logPMMServerVersion(logger, anydbver_common.MakeContainerHostName(logger, namespace, name), pmmPort)

	// nginx "worker_processes auto" starts one worker per host core and sees
	// through both --cpus and --cpuset-cpus: 48 workers on a 48 core host.
	workers := nginxWorkers(args)
	runtools.RunFatal(logger, []string{
		"docker", "exec", anydbver_common.MakeContainerHostName(logger, namespace, name), "bash", "-c",
		fmt.Sprintf("sed -i 's/^worker_processes auto;/worker_processes %d;/' /etc/nginx/nginx.conf && nginx -s reload", workers),
	}, "Error limiting nginx workers", ignoreMsg, true, env)
}

// nginxWorkers is one worker per CPU the container may use, 2 when unlimited.
func nginxWorkers(args map[string]string) int {
	if cpus, err := strconv.ParseFloat(args["cpus"], 64); err == nil && cpus > 0 {
		return int(math.Ceil(cpus))
	}
	if cpuset := args["cpuset"]; cpuset != "" {
		count := 0
		for _, part := range strings.Split(cpuset, ",") {
			bounds := strings.SplitN(part, "-", 2)
			first, err1 := strconv.Atoi(bounds[0])
			last, err2 := strconv.Atoi(bounds[len(bounds)-1])
			if err1 == nil && err2 == nil && last >= first {
				count += last - first + 1
			}
		}
		if count > 0 {
			return count
		}
	}
	return 2
}

var pmmFullVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+`)

// pmmFloatingTag reports whether a pmm-server tag moves between releases. Full
// x.y.z tags don't, so they keep using the cached image.
func pmmFloatingTag(version string) bool {
	return !pmmFullVersion.MatchString(version)
}

var pmmVersionField = regexp.MustCompile(`"version"\s*:\s*"([^"]+)"`)

// logPMMServerVersion prints the release the container actually runs, so a
// floating tag never hides which PMM a test used.
func logPMMServerVersion(logger *log.Logger, container string, port string) {
	out, err := runtools.RunGetOutput(logger, []string{
		"docker", "exec", container, "bash", "-c",
		fmt.Sprintf("curl -skf -u 'admin:%[1]s' https://127.0.0.1:%[2]s/v1/server/version || curl -skf -u 'admin:%[1]s' https://127.0.0.1:%[2]s/v1/version",
			anydbver_common.ANYDBVER_DEFAULT_PASSWORD, port),
	}, "Error reading the PMM Server version", regexp.MustCompile(".*"), false, map[string]string{}, 60)
	if err != nil {
		return
	}
	if m := pmmVersionField.FindStringSubmatch(out); m != nil {
		logger.Printf("PMM Server version: %s", m[1])
	}
}
