package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"windsong/logger"
)

const defaultGitBranch = "develop"

type defaultGitSyncer struct{}

func (g *defaultGitSyncer) Sync(repoURL, postsDir string) error {
	if repoURL == "" {
		return errors.New("POSTS_REPO_URL not configured")
	}
	return g.sync(context.Background(), repoURL, defaultGitBranch, postsDir, false)
}

func (g *defaultGitSyncer) SyncBranch(ctx context.Context, repoURL, branch, dir string) error {
	if repoURL == "" {
		return errors.New("SLIDES_REPO_URL not configured")
	}
	if branch == "" {
		branch = defaultGitBranch
	}
	return g.sync(ctx, repoURL, branch, dir, true)
}

func (g *defaultGitSyncer) sync(ctx context.Context, repoURL, branch, dir string, explicitBranch bool) error {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	if errors.Is(err, os.ErrNotExist) {
		logger.Log.Info().Str("dir", dir).Str("branch", branch).Msg("cloning content repository")
		args := []string{"clone", "--depth", "1"}
		if explicitBranch {
			args = append(args, "--branch", branch)
		}
		return runGit(ctx, "clone", append(args, "--", repoURL, dir)...)
	}
	if err != nil {
		return fmt.Errorf("inspect git checkout: %w", err)
	}

	logger.Log.Info().Str("dir", dir).Str("branch", branch).Msg("updating content repository")
	remoteRef := "refs/remotes/origin/" + branch
	if explicitBranch {
		if err := runGit(ctx, "set origin url", "-C", dir, "remote", "set-url", "origin", repoURL); err != nil {
			return err
		}
		// A shallow checkout only has a fetch refspec for its original branch.
		refspec := "+refs/heads/" + branch + ":" + remoteRef
		if err := runGit(ctx, "fetch", "-C", dir, "fetch", "--depth", "1", "origin", refspec); err != nil {
			return err
		}
	} else if err := runGit(ctx, "fetch", "-C", dir, "fetch", "origin"); err != nil {
		return err
	}
	if err := runGit(ctx, "reset", "-C", dir, "reset", "--hard", remoteRef); err != nil {
		return err
	}
	return runGit(ctx, "clean", "-C", dir, "clean", "-fd")
}

func runGit(ctx context.Context, operation string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w, output: %s", operation, err, output)
	}
	return nil
}
