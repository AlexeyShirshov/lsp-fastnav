package scripts_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fakeCommit = "1111111111111111111111111111111111111111"

func scriptPath(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(wd, "release-milestone.sh")
}

func envWith(overrides map[string]string) []string {
	env := []string{}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if _, replaced := overrides[key]; !replaced {
			env = append(env, kv)
		}
	}
	for key, value := range overrides {
		env = append(env, key+"="+value)
	}
	return env
}

func runScript(t *testing.T, dir, arg string, env map[string]string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", scriptPath(t), arg)
	cmd.Dir = dir
	cmd.Env = envWith(env)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeFakeGH(t *testing.T, prJSON, compareStatus string) (binDir string, env map[string]string) {
	t.Helper()
	binDir = t.TempDir()
	prFile := filepath.Join(binDir, "pr.json")
	if err := os.WriteFile(prFile, []byte(prJSON), 0600); err != nil {
		t.Fatal(err)
	}
	stub := "#!/usr/bin/env bash\n" +
		"case \"${1:-}\" in\n" +
		"pr) cat \"$FAKE_PR_JSON_FILE\" ;;\n" +
		"api) printf '%s\\n' \"$FAKE_COMPARE_STATUS\" ;;\n" +
		"*) echo \"unexpected gh args: $*\" >&2; exit 1 ;;\n" +
		"esac\n"
	ghPath := filepath.Join(binDir, "gh")
	if err := os.WriteFile(ghPath, []byte(stub), 0755); err != nil {
		t.Fatal(err)
	}
	env = map[string]string{
		"PATH":                binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"GITHUB_REPOSITORY":   "AlexeyShirshov/lsp-fastnav",
		"RELEASE_PR":          "2",
		"FAKE_PR_JSON_FILE":   prFile,
		"FAKE_COMPARE_STATUS": compareStatus,
	}
	return binDir, env
}

func prJSON(state, mergedAt, base, head string, cross bool, mergeOID string) string {
	mergeCommit := "null"
	if mergeOID != "" {
		mergeCommit = fmt.Sprintf(`{"oid":%q}`, mergeOID)
	}
	return fmt.Sprintf(`{"state":%q,"mergedAt":%s,"baseRefName":%q,"headRefName":%q,"isCrossRepository":%t,"mergeCommit":%s}`,
		state, mergedAt, base, head, cross, mergeCommit)
}

func TestReleaseMilestoneResolve(t *testing.T) {
	valid := prJSON("MERGED", `"2026-12-23T05:34:41Z"`, "main", "release/0.1.1", false, fakeCommit)
	cases := []struct {
		name          string
		prJSON        string
		compareStatus string
		wantErr       string
	}{
		{name: "merged release PR", prJSON: valid, compareStatus: "ahead"},
		{name: "identical merge commit", prJSON: valid, compareStatus: "identical"},
		{name: "not merged", prJSON: prJSON("OPEN", "null", "main", "release/0.1.1", false, ""), compareStatus: "ahead", wantErr: "not merged"},
		{name: "wrong base", prJSON: prJSON("MERGED", `"2026-12-23T05:34:41Z"`, "release/0.1.1", "feat/x", false, fakeCommit), compareStatus: "ahead", wantErr: "not main"},
		{name: "fork head", prJSON: prJSON("MERGED", `"2026-12-23T05:34:41Z"`, "main", "release/0.1.1", true, fakeCommit), compareStatus: "ahead", wantErr: "fork"},
		{name: "non-release head", prJSON: prJSON("MERGED", `"2026-12-23T05:34:41Z"`, "main", "feat/auto-warmup", false, fakeCommit), compareStatus: "ahead", wantErr: "not a release/X.Y.Z branch"},
		{name: "short version", prJSON: prJSON("MERGED", `"2026-12-23T05:34:41Z"`, "main", "release/0.1", false, fakeCommit), compareStatus: "ahead", wantErr: "not a release/X.Y.Z branch"},
		{name: "missing merge commit", prJSON: prJSON("MERGED", `"2026-12-23T05:34:41Z"`, "main", "release/0.1.1", false, ""), compareStatus: "ahead", wantErr: "no valid merge commit"},
		{name: "merge commit not on main", prJSON: valid, compareStatus: "behind", wantErr: "not an ancestor of main"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, env := writeFakeGH(t, tc.prJSON, tc.compareStatus)
			outFile := filepath.Join(t.TempDir(), "github-output")
			env["GITHUB_OUTPUT"] = outFile
			out, err := runScript(t, t.TempDir(), "resolve", env)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("resolve succeeded (out=%s), want error containing %q", out, tc.wantErr)
				}
				if !strings.Contains(out, tc.wantErr) {
					t.Fatalf("resolve output %q does not contain %q", out, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolve failed: %v\n%s", err, out)
			}
			got, readErr := os.ReadFile(outFile)
			if readErr != nil {
				t.Fatal(readErr)
			}
			want := "version=0.1.1\ntag=v0.1.1\ncommit=" + fakeCommit + "\n"
			if string(got) != want {
				t.Fatalf("outputs = %q, want %q", got, want)
			}
		})
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func setupGitOrigin(t *testing.T) (workDir, commit string) {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	workDir = filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "init", "--bare", origin)
	runGit(t, workDir, "init", "-b", "main")
	runGit(t, workDir, "config", "user.email", "test@example.invalid")
	runGit(t, workDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(workDir, "file.txt"), []byte("one\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, workDir, "add", ".")
	runGit(t, workDir, "commit", "-m", "one")
	commit = runGit(t, workDir, "rev-parse", "HEAD")
	runGit(t, workDir, "remote", "add", "origin", origin)
	runGit(t, workDir, "push", "origin", "main")
	return workDir, commit
}

func prepareEnv(tag, commit string) map[string]string {
	return map[string]string{
		"RELEASE_TAG":     tag,
		"VERIFIED_COMMIT": commit,
	}
}

func TestReleaseMilestonePrepare(t *testing.T) {
	t.Run("creates annotated tag and is idempotent", func(t *testing.T) {
		workDir, commit := setupGitOrigin(t)
		// Simulate a CI runner, which has no git identity configured:
		// annotated tag creation must fall back to the bot identity.
		runGit(t, workDir, "config", "--unset", "user.name")
		runGit(t, workDir, "config", "--unset", "user.email")
		env := prepareEnv("v0.1.1", commit)
		env["HOME"] = t.TempDir()
		env["XDG_CONFIG_HOME"] = filepath.Join(env["HOME"], ".config")
		env["GIT_CONFIG_NOSYSTEM"] = "1"
		out, err := runScript(t, workDir, "prepare", env)
		if err != nil {
			t.Fatalf("prepare failed: %v\n%s", err, out)
		}
		listing := runGit(t, workDir, "ls-remote", "origin", "refs/tags/v0.1.1*")
		if !strings.Contains(listing, commit+"\trefs/tags/v0.1.1^{}") && !strings.Contains(listing, commit+"\trefs/tags/v0.1.1") {
			t.Fatalf("remote tag listing %q does not contain commit %s", listing, commit)
		}
		out, err = runScript(t, workDir, "prepare", env)
		if err != nil {
			t.Fatalf("second prepare failed: %v\n%s", err, out)
		}
		if !strings.Contains(out, "already exists") {
			t.Fatalf("second prepare output %q does not report the existing tag", out)
		}
	})

	t.Run("refuses to move an existing tag", func(t *testing.T) {
		workDir, commit := setupGitOrigin(t)
		runGit(t, workDir, "tag", "-a", "v0.1.1", "-m", "v0.1.1", commit)
		runGit(t, workDir, "push", "origin", "refs/tags/v0.1.1")
		if err := os.WriteFile(filepath.Join(workDir, "file.txt"), []byte("two\n"), 0600); err != nil {
			t.Fatal(err)
		}
		runGit(t, workDir, "add", ".")
		runGit(t, workDir, "commit", "-m", "two")
		other := runGit(t, workDir, "rev-parse", "HEAD")
		out, err := runScript(t, workDir, "prepare", prepareEnv("v0.1.1", other))
		if err == nil {
			t.Fatalf("prepare succeeded (out=%s), want refusal to move the tag", out)
		}
		if !strings.Contains(out, "already points at") {
			t.Fatalf("prepare output %q does not explain the refusal", out)
		}
	})

	t.Run("rejects invalid tag and commit", func(t *testing.T) {
		cases := []struct{ tag, commit string }{
			{tag: "0.1.1", commit: fakeCommit},
			{tag: "v0.1", commit: fakeCommit},
			{tag: "v0.1.1", commit: "short"},
		}
		for _, tc := range cases {
			out, err := runScript(t, t.TempDir(), "prepare", prepareEnv(tc.tag, tc.commit))
			if err == nil {
				t.Fatalf("prepare tag=%q commit=%q succeeded (out=%s), want rejection", tc.tag, tc.commit, out)
			}
		}
	})
}
