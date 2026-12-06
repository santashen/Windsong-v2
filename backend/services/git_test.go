package services

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBranchGitSyncerClonesAndFetchesConfiguredBranch(t *testing.T) {
	source := t.TempDir()
	checkout := filepath.Join(t.TempDir(), "slides")
	git := func(args ...string) {
		t.Helper()
		prefix := []string{"-C", source, "-c", "user.name=Slide Test", "-c", "user.email=slides@example.test", "-c", "commit.gpgsign=false"}
		if data, err := exec.Command("git", append(prefix, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v, output = %s", args, err, data)
		}
	}
	commit := func(content string) {
		t.Helper()
		putSlideFile(t, source, "", "branch.txt", content)
		git("add", "--", "branch.txt")
		git("commit", "-m", content)
	}
	git("init", "--initial-branch=develop")
	commit("develop")
	git("checkout", "-b", "slides-release")
	commit("first release")
	git("checkout", "develop")
	repoURL := (&url.URL{Scheme: "file", Path: source}).String()
	gitSyncer := &defaultGitSyncer{}
	sync := func(branch, want string) {
		t.Helper()
		if err := gitSyncer.SyncBranch(context.Background(), repoURL, branch, checkout); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(filepath.Join(checkout, "branch.txt")); err != nil || string(data) != want {
			t.Fatalf("checkout contains %q, want %q, err = %v", data, want, err)
		}
	}
	sync("slides-release", "first release")
	git("checkout", "slides-release")
	commit("next release")
	untracked := putSlideFile(t, checkout, "", "untracked.txt", "temp")
	sync("slides-release", "next release")
	if _, err := os.Stat(untracked); !os.IsNotExist(err) {
		t.Fatalf("untracked checkout file stat = %v", err)
	}
	sync("develop", "develop")
}
