package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Releases is where todomux's releases are published. Each has an archive
// for every system it is built for, and their checksums, under names that
// .goreleaser.yaml keeps the same from one release to the next.
const Releases = "https://github.com/dsrosen6/todomux/releases"

const (
	// checksumsName is the file with the SHA-256 of each archive.
	checksumsName = "checksums.txt"
	// maxDownload is far more than any file of a release has.
	maxDownload = 256 << 20
	// askLimit is how long a small answer may take, and downloadLimit how
	// long an archive may, on a slow line.
	askLimit      = 30 * time.Second
	downloadLimit = 15 * time.Minute
)

// releases reads the releases published at an address laid out as
// [Releases] is.
type releases string

// latest is the version of the latest release: /latest leads to its page,
// which its tag names. Unlike GitHub's API, that has no hourly limit.
func (r releases) latest(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	resp, err := r.request(ctx, http.MethodHead, "/latest")
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("it answered %s", resp.Status)
	}
	dir, version := path.Split(resp.Request.URL.Path)
	if path.Base(dir) != "tag" || !strings.HasPrefix(version, "v") {
		return "", errors.New("it named no release")
	}
	return version, nil
}

// archive downloads the archive of version for a system, and checks it
// against the release's checksums.
func (r releases) archive(ctx context.Context, version, goos, goarch string) ([]byte, error) {
	name := fmt.Sprintf("todomux_%s_%s.tar.gz", goos, goarch)
	sums, err := r.file(ctx, askLimit, version, checksumsName)
	if err != nil {
		return nil, err
	}
	want := checksum(sums, name)
	if want == "" {
		return nil, fmt.Errorf("todomux %s has no build for this machine (%s/%s)", version, goos, goarch)
	}
	b, err := r.file(ctx, downloadLimit, version, name)
	if err != nil {
		return nil, err
	}
	if got := sha256.Sum256(b); !strings.EqualFold(hex.EncodeToString(got[:]), want) {
		return nil, fmt.Errorf("the downloaded %s doesn't match the checksum of todomux %s, so it wasn't installed", name, version)
	}
	return b, nil
}

// checksum is the one sums, which has a line `<SHA-256>  <name>` for each
// file, gives for name, or empty if it has none.
func checksum(sums []byte, name string) string {
	for line := range strings.Lines(string(sums)) {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return f[0]
		}
	}
	return ""
}

// file downloads one file of version's release.
func (r releases) file(ctx context.Context, limit time.Duration, version, name string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	resp, err := r.request(ctx, http.MethodGet, "/download/"+url.PathEscape(version)+"/"+name)
	if err != nil {
		return nil, fmt.Errorf("downloading %s of todomux %s: %w", name, version, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("the release of todomux %s has no %s", version, name)
	default:
		return nil, fmt.Errorf("downloading %s of todomux %s: the answer was %s", name, version, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload))
	if err != nil {
		return nil, fmt.Errorf("downloading %s of todomux %s: %w", name, version, inWords(err))
	}
	return b, nil
}

// releaseClient keeps no connection open for a next request, as an app that
// has looked for a release makes no other for a day.
var releaseClient = &http.Client{Transport: &http.Transport{
	Proxy:             http.ProxyFromEnvironment,
	DisableKeepAlives: true,
}}

// request asks for a path under r, following redirects. An error says what
// went wrong without the address.
func (r releases) request(ctx context.Context, method, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, string(r)+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := releaseClient.Do(req)
	if e, ok := errors.AsType[*url.Error](err); ok {
		err = e.Err
	}
	return resp, inWords(err)
}

// inWords says plainly that the time was up, which Go doesn't.
func inWords(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("it took too long")
	}
	return err
}

// unpack writes the todomux in archive, a release's, to w.
func unpack(archive []byte, w io.Writer) error {
	z, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	files := tar.NewReader(z)
	for {
		h, err := files.Next()
		if err == io.EOF {
			return errors.New("the archive has no todomux in it")
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && path.Clean(h.Name) == "todomux" {
			_, err = io.Copy(w, files)
			return err
		}
	}
}
