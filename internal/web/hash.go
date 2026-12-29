// Source hash of the web app, shared by the build stamp and the checker.
//
// The algorithm matches web/scripts/web-build.ts: every file under web/
// except node_modules/, tests/ and the root package.json, in sorted
// relative-path order, each fed to SHA-256 as "<path>\0<bytes>\0" with
// forward slashes in the path. The package name is the binary identity,
// which tools/init renames without a rebuild, so it stays out of the
// hash; dependencies are covered by bun.lock.
package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// SourceHash computes the SHA-256 of the web sources rooted at dir.
func SourceHash(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Name() == "node_modules" || entry.Name() == "tests" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil // a symlinked node_modules is not a source either
		}
		if entry.IsDir() {
			return nil
		}
		if rel, relErr := filepath.Rel(dir, path); relErr == nil && rel == "package.json" {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	hash := sha256.New()
	for _, file := range files {
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		hash.Write([]byte(filepath.ToSlash(rel)))
		hash.Write([]byte{0})
		hash.Write(data)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

var sourceHashMetaRe = regexp.MustCompile(`<meta name="web-source-hash" content="([0-9a-f]+)"`)

// StampedHash returns the web-source-hash recorded in a built index.html.
func StampedHash(indexHTML []byte) (string, error) {
	match := sourceHashMetaRe.FindSubmatch(indexHTML)
	if match == nil {
		return "", fmt.Errorf("index.html has no web-source-hash meta tag; run make web")
	}
	return string(match[1]), nil
}

// Check compares the stamp of the embedded index.html with the sources at
// webDir and reports whether dist/ is current.
func Check(webDir string) (stamped string, current string, err error) {
	index, err := IndexHTML()
	if err != nil {
		return "", "", err
	}
	stamped, err = StampedHash(index)
	if err != nil {
		return "", "", err
	}
	current, err = SourceHash(webDir)
	if err != nil {
		return "", "", err
	}
	if stamped != current {
		return stamped, current, fmt.Errorf("internal/web/dist is stale (stamp %s, sources %s); run make web", stamped[:12], current[:12])
	}
	return stamped, current, nil
}

// HasDist reports whether the embedded build looks complete.
func HasDist() bool {
	index, err := IndexHTML()
	return err == nil && strings.Contains(string(index), `id="root"`)
}
