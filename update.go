package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const maxUpdateSize = 64 << 20

type updater struct {
	client      *http.Client
	releasesURL string
	platform    string
}

func updateApp() error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate installed binary: %w", err)
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return fmt.Errorf("resolve installed binary: %w", err)
	}
	u := updater{
		client:      &http.Client{Timeout: 2 * time.Minute},
		releasesURL: "https://github.com/Zihad550/go-timer/releases",
		platform:    runtime.GOOS + "_" + runtime.GOARCH,
	}
	return u.update(executable, version, os.Stdout)
}

// latestTag reads the tag from the redirect that GitHub's latest release page
// returns. The GitHub API is avoided because its unauthenticated rate limit is
// shared by everyone on the same IP address.
func (u updater) latestTag() (string, error) {
	url := u.releasesURL + "/latest"
	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "go-timer-updater")
	client := *u.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	location, err := resp.Location()
	if err != nil {
		return "", fmt.Errorf("HEAD %s: %s", url, resp.Status)
	}
	_, tag, _ := strings.Cut(location.Path, "/releases/tag/")
	if tag == "" {
		return "", fmt.Errorf("no release tag in redirect to %s", location)
	}
	return tag, nil
}

func (u updater) download(url string, dst io.Writer, limit int64) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "go-timer-updater")
	resp, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return fmt.Errorf("download exceeds %d bytes", limit)
	}
	return nil
}

func (u updater) update(executable, currentVersion string, output io.Writer) error {
	tag, err := u.latestTag()
	if err != nil {
		return fmt.Errorf("check latest release: %w", err)
	}
	if strings.TrimPrefix(currentVersion, "v") == strings.TrimPrefix(tag, "v") {
		fmt.Fprintf(output, "Already up to date (%s).\n", tag)
		return nil
	}

	archiveName := "go-timer_" + u.platform + ".tar.gz"
	// Download from the tag, not "latest", so both files are from one release
	downloadURL := u.releasesURL + "/download/" + tag + "/"
	var checksums bytes.Buffer
	if err := u.download(downloadURL+"checksums.txt", &checksums, 1<<20); err != nil {
		return fmt.Errorf("download checksums: %w", err)
	}
	var expectedHash []byte
	listed := false
	for _, line := range strings.Split(checksums.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == archiveName {
			listed = true
			expectedHash, _ = hex.DecodeString(fields[0])
			break
		}
	}
	if !listed {
		return fmt.Errorf("release %s has no binary for %s", tag, u.platform)
	}
	if len(expectedHash) != sha256.Size {
		return fmt.Errorf("invalid checksum for %s", archiveName)
	}

	archive, err := os.CreateTemp("", "go-timer-update-*.tar.gz")
	if err != nil {
		return fmt.Errorf("create archive file: %w", err)
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	fmt.Fprintf(output, "Updating %s to %s...\n", currentVersion, tag)
	hash := sha256.New()
	if err := u.download(downloadURL+archiveName, io.MultiWriter(archive, hash), maxUpdateSize); err != nil {
		return fmt.Errorf("download release: %w", err)
	}
	if !bytes.Equal(hash.Sum(nil), expectedHash) {
		return fmt.Errorf("checksum mismatch for %s", archiveName)
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := installUpdate(archive, executable); err != nil {
		return err
	}
	fmt.Fprintf(output, "Updated to %s. Run go-timer again to use it.\n", tag)
	return nil
}

func installUpdate(archive io.Reader, executable string) error {
	info, err := os.Stat(executable)
	if err != nil {
		return fmt.Errorf("inspect installed binary: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("installed binary is not a regular file: %s", executable)
	}
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("open release archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("release archive does not contain go-timer")
		}
		if err != nil {
			return fmt.Errorf("read release archive: %w", err)
		}
		if header.Name != "go-timer" && header.Name != "./go-timer" {
			continue
		}
		if !header.FileInfo().Mode().IsRegular() || header.Size <= 0 || header.Size > maxUpdateSize {
			return fmt.Errorf("invalid go-timer binary in release archive")
		}
		// Stage beside the executable so rename replaces it atomically.
		replacement, err := os.CreateTemp(filepath.Dir(executable), ".go-timer-update-*")
		if err != nil {
			return fmt.Errorf("create replacement beside %s (installation directory must be writable): %w", executable, err)
		}
		defer os.Remove(replacement.Name())
		defer replacement.Close()
		if _, err := io.CopyN(replacement, tr, header.Size); err != nil {
			return fmt.Errorf("extract update: %w", err)
		}
		if err := replacement.Chmod(info.Mode().Perm()); err != nil {
			return fmt.Errorf("set update permissions: %w", err)
		}
		if err := replacement.Sync(); err != nil {
			return fmt.Errorf("sync update: %w", err)
		}
		if err := replacement.Close(); err != nil {
			return fmt.Errorf("close update: %w", err)
		}
		if err := os.Rename(replacement.Name(), executable); err != nil {
			return fmt.Errorf("replace %s: %w", executable, err)
		}
		return nil
	}
}
