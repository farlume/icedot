package skills

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// GitHubSource is a parsed "owner/repo[/path]" or github.com URL.
type GitHubSource struct {
	Owner, Repo, Ref, Path string
}

var reRepoPart = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ParseGitHub accepts
//
//	owner/repo
//	owner/repo/sub/dir
//	https://github.com/owner/repo
//	https://github.com/owner/repo/tree/<ref>/sub/dir
//	https://github.com/owner/repo/blob/<ref>/sub/dir/SKILL.md
func ParseGitHub(s string) (GitHubSource, error) {
	var g GitHubSource
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ".git")
	for _, p := range []string{"https://", "http://", "www."} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimPrefix(s, "github.com/")
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if len(parts) < 2 || !reRepoPart.MatchString(parts[0]) || !reRepoPart.MatchString(parts[1]) {
		return g, errors.New("看不懂这个 GitHub 地址，请用 owner/repo 或 https://github.com/owner/repo/tree/分支/路径")
	}
	g.Owner, g.Repo = parts[0], parts[1]
	rest := parts[2:]
	if len(rest) >= 2 && (rest[0] == "tree" || rest[0] == "blob") {
		g.Ref, rest = rest[1], rest[2:]
	}
	if len(rest) > 0 && rest[len(rest)-1] == "SKILL.md" {
		rest = rest[:len(rest)-1]
	}
	g.Path = path.Clean("/" + strings.Join(rest, "/"))[1:]
	return g, nil
}

func (g GitHubSource) String() string {
	s := g.Owner + "/" + g.Repo
	if g.Ref != "" {
		s += "@" + g.Ref
	}
	if g.Path != "" {
		s += "/" + g.Path
	}
	return s
}

// Download limits.
const (
	maxArchive       = 60 << 20
	maxExtracted     = 200 << 20
	maxArchiveMember = 10 << 20
)

// Fetch downloads the repository archive into dir and returns the local path
// of g.Path inside it.
func (g GitHubSource) Fetch(ctx context.Context, client *http.Client, dir string) (string, error) {
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	ref := g.Ref
	if ref == "" {
		ref = "HEAD"
	}
	url := fmt.Sprintf("https://codeload.github.com/%s/%s/tar.gz/%s", g.Owner, g.Repo, ref)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载失败：%w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", fmt.Errorf("仓库 %s/%s 或分支 %s 不存在（或不是公开仓库）", g.Owner, g.Repo, ref)
	case resp.StatusCode/100 != 2:
		return "", fmt.Errorf("下载失败：GitHub 返回 %d", resp.StatusCode)
	}
	if err := extractTarGz(io.LimitReader(resp.Body, maxArchive+1), dir); err != nil {
		return "", err
	}
	// The archive has one top-level folder: <repo>-<ref>/.
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return "", errors.New("压缩包结构不对")
	}
	root := filepath.Join(dir, entries[0].Name(), filepath.FromSlash(g.Path))
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("仓库里没有目录 %s", g.Path)
	}
	return root, nil
}

// extractTarGz unpacks regular files and directories only, refusing paths
// that escape dir.
func extractTarGz(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("压缩包损坏：%w", err)
	}
	tr := tar.NewReader(gz)
	var total int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return errors.New("压缩包不完整或超过 60MB")
			}
			return err
		}
		name := path.Clean("/" + h.Name)[1:]
		if name == "" || strings.HasPrefix(name, "..") {
			continue
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if h.Size > maxArchiveMember {
				continue // big binaries are never part of a usable skill
			}
			total += h.Size
			if total > maxExtracted {
				return errors.New("仓库解压后太大")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.FileInfo().Mode()&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, io.LimitReader(tr, h.Size))
			f.Close()
			if err != nil {
				return err
			}
		default:
			// symlinks, devices, pax headers: skipped
		}
	}
}
