package adapters

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/russ-p/paseka/internal/gitroot"
)

// deletedFileHash marks a tracked path that was already absent from the working
// tree when the baseline was captured. Real git blob hashes are hex strings, so
// the sentinel cannot collide with one.
const deletedFileHash = "<deleted>"

// submoduleUnresolvedHash marks a gitlink whose checked-out commit could not be
// read: an uninitialised, half-cloned, or otherwise broken submodule. Hashing such
// a path consistently keeps it from becoming attributable by itself, because the
// superproject diff cannot express a change it cannot name.
const submoduleUnresolvedHash = "<submodule-unresolved>"

// WorkspaceBaseline captures tracked dirty state before an adapter run.
type WorkspaceBaseline struct {
	BaseSHA    string
	FileHashes map[string]string // repo-relative path -> git blob hash or deletedFileHash
}

// CaptureWorkspaceBaseline records HEAD and hashes of files dirty vs HEAD.
// workspace may be the git root or a sector subdirectory; paths are always
// resolved against the repository toplevel.
func CaptureWorkspaceBaseline(ctx context.Context, workspace string) (WorkspaceBaseline, error) {
	root, err := gitroot.Find(workspace)
	if err != nil {
		return WorkspaceBaseline{}, err
	}
	baseSHA, err := gitRevParse(ctx, root, "HEAD")
	if err != nil {
		return WorkspaceBaseline{}, err
	}
	files, err := gitDiffNameOnly(ctx, root)
	if err != nil {
		return WorkspaceBaseline{}, err
	}
	hashes := make(map[string]string, len(files))
	for _, file := range files {
		hash, err := workspaceFileHash(ctx, root, file)
		if err != nil {
			return WorkspaceBaseline{}, err
		}
		hashes[file] = hash
	}
	return WorkspaceBaseline{
		BaseSHA:    baseSHA,
		FileHashes: hashes,
	}, nil
}

// AttributableDiff returns git diff HEAD for tracked files whose content changed since baseline.
// workspace may be the git root or a sector subdirectory.
//
// A gitlink (submodule) counts as changed only when its checked-out commit moved: uncommitted
// content inside a submodule changes nothing a superproject diff can express.
func AttributableDiff(ctx context.Context, workspace string, baseline WorkspaceBaseline) (string, error) {
	root, err := gitroot.Find(workspace)
	if err != nil {
		return "", err
	}
	files, err := gitDiffNameOnly(ctx, root)
	if err != nil {
		return "", err
	}
	var attributable []string
	for _, file := range files {
		hash, err := workspaceFileHash(ctx, root, file)
		if err != nil {
			return "", err
		}
		prev, ok := baseline.FileHashes[file]
		if !ok {
			prev = recordedGitlinkHash(ctx, root, file)
		}
		if prev != hash {
			attributable = append(attributable, file)
		}
	}
	if len(attributable) == 0 {
		return "", nil
	}
	return gitDiffFiles(ctx, root, attributable)
}

// recordedGitlinkHash returns the submodule commit HEAD records for file, and "" for
// anything that is not a gitlink worktree.
//
// The baseline map only holds paths that were dirty when it was captured, so a gitlink that
// was clean then is absent from it. Absence means "as recorded", not "unknown": without the
// recorded commit, a submodule that merely gained uncommitted content during the run would
// look changed and turn into a proposal whose only line is an unusable "-dirty" commit.
func recordedGitlinkHash(ctx context.Context, repoRoot, file string) string {
	info, err := os.Lstat(filepath.Join(repoRoot, file))
	if err != nil || !info.IsDir() {
		return ""
	}
	out, err := gitOutput(exec.CommandContext(ctx, "git", "rev-parse", "--verify", "HEAD:"+file), repoRoot)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func gitRevParse(ctx context.Context, repoRoot, ref string) (string, error) {
	out, err := gitOutput(exec.CommandContext(ctx, "git", "rev-parse", ref), repoRoot)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func gitDiffNameOnly(ctx context.Context, repoRoot string) ([]string, error) {
	out, err := gitOutput(exec.CommandContext(ctx, "git", "diff", "HEAD", "--name-only", "-z"), repoRoot)
	if err != nil {
		out, err = gitOutput(exec.CommandContext(ctx, "git", "diff", "--name-only", "-z"), repoRoot)
		if err != nil {
			return nil, err
		}
	}
	return splitPathList(out), nil
}

// splitPathList parses git's -z output: NUL-separated paths, never quoted.
func splitPathList(out []byte) []string {
	parts := strings.Split(string(out), "\x00")
	files := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		files = append(files, filepath.ToSlash(part))
	}
	return files
}

// workspaceFileHash hashes the working-tree content of file. A path that git
// lists as changed but that no longer exists (deletion, rename source) hashes to
// deletedFileHash instead of failing hash-object, and a gitlink (submodule) hashes
// to its checked-out commit instead of being handed to hash-object, which cannot
// hash a directory.
func workspaceFileHash(ctx context.Context, repoRoot, file string) (string, error) {
	info, err := os.Lstat(filepath.Join(repoRoot, file))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return deletedFileHash, nil
		}
		return "", err
	}
	if info.IsDir() {
		return submoduleHeadHash(ctx, repoRoot, file), nil
	}
	return gitHashObject(ctx, repoRoot, file)
}

// submoduleHeadHash resolves the commit a gitlink directory has checked out.
//
// git lists a gitlink in diff HEAD both when the submodule commit moved and when its
// worktree merely carries uncommitted content, so this hash is what tells the two apart:
// only a moved commit changes it, which is also the only submodule change a superproject
// diff can express. Dirty content inside a submodule therefore stays unattributable
// instead of aborting collection with "Unable to hash <path>".
//
// A directory that is not its own worktree — an empty or broken submodule resolves
// upward to the parent repository — hashes to submoduleUnresolvedHash rather than to a
// head borrowed from the superproject.
func submoduleHeadHash(ctx context.Context, repoRoot, file string) string {
	dir := filepath.Join(repoRoot, file)
	if !isOwnWorktree(ctx, dir) {
		return submoduleUnresolvedHash
	}
	head, err := gitRevParse(ctx, dir, "HEAD")
	if err != nil {
		return submoduleUnresolvedHash
	}
	return head
}

// isOwnWorktree reports whether dir is the toplevel of its own repository. Without the
// check, git answers for the superproject when the submodule has no worktree of its own.
func isOwnWorktree(ctx context.Context, dir string) bool {
	out, err := gitOutput(exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel"), dir)
	if err != nil {
		return false
	}
	toplevel, err := os.Stat(strings.TrimSpace(string(out)))
	if err != nil {
		return false
	}
	self, err := os.Stat(dir)
	if err != nil {
		return false
	}
	return os.SameFile(toplevel, self)
}

func gitHashObject(ctx context.Context, repoRoot, file string) (string, error) {
	out, err := gitOutput(exec.CommandContext(ctx, "git", "hash-object", file), repoRoot)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func gitDiffFiles(ctx context.Context, repoRoot string, files []string) (string, error) {
	args := append([]string{"diff", "HEAD", "--"}, files...)
	out, err := gitOutput(exec.CommandContext(ctx, "git", args...), repoRoot)
	if err != nil {
		args = append([]string{"diff", "--"}, files...)
		out, err = gitOutput(exec.CommandContext(ctx, "git", args...), repoRoot)
		if err != nil {
			return "", err
		}
	}
	return string(out), nil
}

func gitOutput(cmd *exec.Cmd, dir string) ([]byte, error) {
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	return out, nil
}
