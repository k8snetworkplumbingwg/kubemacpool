package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

type openerWorkflow struct {
	Jobs map[string]struct {
		If    string `json:"if"`
		Steps []struct {
			Name string `json:"name"`
			If   string `json:"if"`
			Run  string `json:"run"`
		} `json:"steps"`
	} `json:"jobs"`
}

func TestSecurityWorkflowDecisions(t *testing.T) {
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, ".github/workflows/renovate-pr-opener.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow openerWorkflow
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	var securityStep, vendorCondition string
	for _, step := range workflow.Jobs["validate"].Steps {
		switch step.Name {
		case "Validate security update":
			securityStep = step.Run
		case "Validate vendoring and Go version":
			vendorCondition = step.If
		}
	}
	if securityStep == "" || vendorCondition == "" {
		t.Fatal("security or vendoring step missing")
	}

	var config struct {
		PRCreation string `json:"prCreation"`
		Alerts     struct {
			PRCreation                  string `json:"prCreation"`
			DependencyDashboardApproval bool   `json:"dependencyDashboardApproval"`
		} `json:"vulnerabilityAlerts"`
	}
	data, err = os.ReadFile(filepath.Join(root, "renovate.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if config.PRCreation != "status-success" || config.Alerts.PRCreation != "approval" || config.Alerts.DependencyDashboardApproval {
		t.Fatal("Renovate must create security branches without automatically opening their PRs")
	}

	wrapper, err := os.ReadFile(filepath.Join(root, "hack/renovate-security-gate.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, result               string
		gateExit, diffExit         int
		makeFails, nonSecurity     bool
		wantStatus                 string
		wantSuccess, open, cleanup bool
		vendor                     bool
	}{
		{"approved", `{"sanity_passed":true,"threshold_passed":true,"needs_review":false,"cvss_assessments":[]}`, 0, 1, false, false, "0", true, true, false, true},
		{"rejected", `{"sanity_passed":true,"threshold_passed":false,"needs_review":false,"cvss_assessments":[]}`, 1, 1, false, false, "1", true, false, true, false},
		{"held", `{"sanity_passed":true,"threshold_passed":false,"needs_review":true,"cvss_assessments":[{"status":"UNCLEAR","cve":"CVE-2026-1234","osv":"GO-2026-1234","score":null}]}`, 3, 1, false, false, "3", true, false, false, false},
		{"scan failure", "", 0, 1, true, false, "2", false, false, true, false},
		{"gate error without result", "", 1, 1, false, false, "2", false, false, true, false},
		{"gate error with rejection result", `{"sanity_passed":true,"threshold_passed":false,"needs_review":false,"cvss_assessments":[]}`, 2, 1, false, false, "2", false, false, true, false},
		{"incomplete result", `{"sanity_passed":false}`, 1, 1, false, false, "2", false, false, true, false},
		{"inconsistent result", `{"sanity_passed":true,"threshold_passed":true,"needs_review":false,"cvss_assessments":[]}`, 1, 1, false, false, "2", false, false, true, false},
		{"cleanup failure after rejection", `{"sanity_passed":true,"threshold_passed":false,"needs_review":false,"cvss_assessments":[]}`, 1, 1, false, false, "", false, false, true, false},
		{"artifact failure after rejection", `{"sanity_passed":true,"threshold_passed":false,"needs_review":false,"cvss_assessments":[]}`, 1, 1, false, false, "", false, false, true, false},
		{"git failure", "", 0, 2, false, false, "", false, false, true, false},
		{"security update without Go changes", "", 0, 0, false, false, "skipped", true, true, false, true},
		{"non-security update", "", 0, 0, false, true, "", true, true, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, content string, mode os.FileMode) {
				t.Helper()
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), mode); err != nil {
					t.Fatal(err)
				}
			}
			write("hack/renovate-security-gate.sh", string(wrapper), 0755)
			write("bin/git", `#!/usr/bin/env bash
case "$1" in
  diff) exit "$DIFF_STATUS" ;;
  merge-base) echo abc ;;
  worktree) if [[ "$2" == remove && "$REMOVE_FAIL" == true ]]; then exit 1; fi ;;
  *) exit 1 ;;
esac
`, 0755)
			write("bin/make", "#!/usr/bin/env bash\nif [[ \"$MAKE_FAIL\" == true ]]; then exit 1; fi\n", 0755)
			write("bin/cp", "#!/usr/bin/env bash\nif [[ \"$ARTIFACT_FAIL\" == true ]]; then exit 1; fi\nexec /usr/bin/cp \"$@\"\n", 0755)
			write("build/_output/bin/renovate-security-gate", `#!/usr/bin/env bash
while (($#)); do
  if [[ "$1" == "--result" ]]; then
    if [[ -n "$MOCK_RESULT" ]]; then printf '%s' "$MOCK_RESULT" > "$2"; fi
    break
  fi
  shift
done
exit "$MOCK_GATE_STATUS"
`, 0755)
			write("output", "", 0600)
			status, needsReview := "", ""
			success := true
			if !tc.nonSecurity {
				cmd := exec.Command("bash", "-e", "-c", securityStep)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(),
					"PATH="+filepath.Join(dir, "bin")+":"+os.Getenv("PATH"),
					"GITHUB_OUTPUT="+filepath.Join(dir, "output"),
					"ARTIFACT_DIR="+filepath.Join(dir, "artifacts"),
					"BASE_REF=origin/main",
					"DIFF_STATUS="+strconv.Itoa(tc.diffExit),
					"MOCK_GATE_STATUS="+strconv.Itoa(tc.gateExit),
					"MOCK_RESULT="+tc.result,
					"MAKE_FAIL="+strconv.FormatBool(tc.makeFails),
					"REMOVE_FAIL="+strconv.FormatBool(tc.name == "cleanup failure after rejection"),
					"ARTIFACT_FAIL="+strconv.FormatBool(tc.name == "artifact failure after rejection"),
				)
				output, err := cmd.CombinedOutput()
				success = err == nil
				if success != tc.wantSuccess {
					t.Fatalf("security step success = %v, output:\n%s", success, output)
				}
				output, err = os.ReadFile(filepath.Join(dir, "output"))
				if err != nil {
					t.Fatal(err)
				}
				if tc.name == "held" && !strings.Contains(string(output), "review_ids=CVE-2026-1234\n") {
					t.Fatalf("missing review issue identifier in output:\n%s", output)
				}
				for _, line := range strings.Split(string(output), "\n") {
					key, value, found := strings.Cut(line, "=")
					if found && key == "gate_status" {
						status = value
					} else if found && key == "needs_review" {
						needsReview = value
					}
				}
			}
			if status != tc.wantStatus {
				t.Fatalf("gate status = %q, want %q", status, tc.wantStatus)
			}

			validateResult := "success"
			if !success {
				validateResult = "failure"
			}
			ref := "refs/heads/renovate/security/test"
			if tc.nonSecurity {
				ref = "refs/heads/renovate/test"
			}
			vars := map[string]string{
				"needs.validate.result":               validateResult,
				"needs.open-pr.result":                "skipped",
				"needs.validate.outputs.gate_status":  status,
				"needs.validate.outputs.needs_review": needsReview,
				"steps.security.outputs.gate_status":  status,
			}
			open := evaluateCondition(t, workflow.Jobs["open-pr"].If, ref, vars)
			cleanup := evaluateCondition(t, workflow.Jobs["cleanup"].If, ref, vars)
			vendor := success && evaluateCondition(t, vendorCondition, ref, vars)
			if open != tc.open || cleanup != tc.cleanup || vendor != tc.vendor {
				t.Fatalf("open=%v cleanup=%v vendor=%v; want %v %v %v",
					open, cleanup, vendor, tc.open, tc.cleanup, tc.vendor)
			}
		})
	}
	t.Run("cancelled validation keeps the branch", func(t *testing.T) {
		vars := map[string]string{
			"needs.validate.result":               "cancelled",
			"needs.open-pr.result":                "skipped",
			"needs.validate.outputs.gate_status":  "1",
			"needs.validate.outputs.needs_review": "false",
		}
		if evaluateCondition(t, workflow.Jobs["cleanup"].If, "refs/heads/renovate/security/test", vars) {
			t.Fatal("cancelled validation must not delete the branch")
		}
	})
}

func TestGateExitDistinguishesErrorsFromRejections(t *testing.T) {
	if os.Getenv("GATE_TEST_CHILD") == "1" {
		os.Args = []string{"renovate-security-gate", "--base", os.Getenv("GATE_TEST_BASE"), "--candidate", os.Getenv("GATE_TEST_CANDIDATE")}
		main()
		return
	}
	dir := t.TempDir()
	emptyScan := filepath.Join(dir, "scan.json")
	if err := os.WriteFile(emptyScan, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		base string
		code int
	}{
		{"rejected update", emptyScan, 1},
		{"unreadable scan", filepath.Join(dir, "missing.json"), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestGateExitDistinguishesErrorsFromRejections$")
			cmd.Env = append(os.Environ(), "GATE_TEST_CHILD=1", "GATE_TEST_BASE="+tc.base, "GATE_TEST_CANDIDATE="+emptyScan)
			output, err := cmd.CombinedOutput()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != tc.code {
				t.Fatalf("exit error = %v, want code %d; output:\n%s", err, tc.code, output)
			}
		})
	}
}

// These workflow conditions use only string comparisons, boolean operators,
// always(), and startsWith(), whose equivalent Bash expressions are tested.
func evaluateCondition(t *testing.T, condition, ref string, vars map[string]string) bool {
	t.Helper()
	for _, prefix := range []string{"refs/heads/renovate/security/", "refs/heads/renovate/"} {
		call := fmt.Sprintf("startsWith(github.ref, '%s')", prefix)
		value := strconv.FormatBool(strings.HasPrefix(ref, prefix))
		condition = strings.ReplaceAll(condition, call, "( '"+value+"' == 'true' )")
	}
	condition = strings.ReplaceAll(condition, "always()", "( 'true' == 'true' )")
	for key, value := range vars {
		condition = strings.ReplaceAll(condition, key, "'"+value+"'")
	}
	condition = strings.ReplaceAll(condition, "!(", "! (")
	cmd := exec.Command("bash", "-c", "[[ "+condition+" ]]")
	if output, err := cmd.CombinedOutput(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return false
		}
		t.Fatalf("invalid workflow condition %q: %s (%v)", condition, output, err)
	}
	return true
}
