// Command webbuild builds the embedded web panel with Go only: it
// installs the npm packages pinned in web/package-lock.json (verifying
// the sha512 integrity of each tarball), compiles the Tailwind CSS with
// the official standalone Tailwind binary, bundles the React app with
// esbuild and stamps internal/web/dist/index.html with the source hash
// that tools/checkweb verifies. No Bun and no Node are used to build.
//
// Usage (from the repository root or from web/):
//
//	go run ./tools/webbuild         build the panel into internal/web/dist
//	go run ./tools/webbuild test    bundle and run the web tests with node --test
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/evanw/esbuild/pkg/api"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "webbuild:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	root, err := findRoot()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "test" {
		return runTests(root)
	}
	if len(args) > 0 {
		return fmt.Errorf("unknown argument %q (want none, or test)", args[0])
	}
	return build(root)
}

// findRoot walks up from the working directory to the repository root
// (the directory that holds web/package-lock.json and internal/web).
func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if fileExists(filepath.Join(dir, "web", "package-lock.json")) && dirExists(filepath.Join(dir, "internal", "web")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("repository root not found (no web/package-lock.json above %s)", dir)
		}
		dir = parent
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
func dirExists(p string) bool  { st, err := os.Stat(p); return err == nil && st.IsDir() }

func cacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "termfy-webbuild")
	return dir, os.MkdirAll(dir, 0o755)
}

// ---------- package installation from package-lock.json ----------

type lockPackage struct {
	Version   string `json:"version"`
	Resolved  string `json:"resolved"`
	Integrity string `json:"integrity"`
}

type packageLock struct {
	LockfileVersion int                    `json:"lockfileVersion"`
	Packages        map[string]lockPackage `json:"packages"`
}

func installPackages(root string) error {
	webDir := filepath.Join(root, "web")
	lockBytes, err := os.ReadFile(filepath.Join(webDir, "package-lock.json"))
	if err != nil {
		return err
	}
	var lock packageLock
	if err := json.Unmarshal(lockBytes, &lock); err != nil {
		return fmt.Errorf("package-lock.json: %w", err)
	}
	nmDir := filepath.Join(webDir, "node_modules")
	stateFile := filepath.Join(nmDir, ".webbuild-state")
	lockHash := sha256Hex(lockBytes)
	if data, err := os.ReadFile(stateFile); err == nil && string(data) == lockHash && dirExists(filepath.Join(nmDir, "react")) {
		return nil
	}
	cache, err := cacheDir()
	if err != nil {
		return err
	}
	tarballDir := filepath.Join(cache, "tarballs")
	if err := os.MkdirAll(tarballDir, 0o755); err != nil {
		return err
	}
	paths := make([]string, 0, len(lock.Packages))
	for p := range lock.Packages {
		if p != "" {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	client := &http.Client{Timeout: 5 * time.Minute}
	installed := 0
	for _, p := range paths {
		pkg := lock.Packages[p]
		if pkg.Resolved == "" {
			continue
		}
		dest := filepath.Join(webDir, filepath.FromSlash(p))
		cacheFile := filepath.Join(tarballDir, sha256Hex([]byte(pkg.Resolved))+".tgz")
		if err := downloadVerified(client, pkg, cacheFile); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if err := extractTarball(cacheFile, dest); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		installed++
	}
	if err := os.MkdirAll(nmDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(stateFile, []byte(lockHash), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "webbuild: installed %d packages from package-lock.json\n", installed)
	return nil
}

func downloadVerified(client *http.Client, pkg lockPackage, dest string) error {
	if data, err := os.ReadFile(dest); err == nil {
		if integrityOK(pkg.Integrity, data) {
			return nil
		}
	}
	resp, err := client.Get(pkg.Resolved)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: HTTP %d", pkg.Resolved, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if !integrityOK(pkg.Integrity, data) {
		return fmt.Errorf("integrity mismatch for %s", pkg.Resolved)
	}
	return os.WriteFile(dest, data, 0o644)
}

// integrityOK checks an npm "sha512-<base64>" integrity string.
func integrityOK(integrity string, data []byte) bool {
	algo, encoded, ok := strings.Cut(integrity, "-")
	if !ok || algo != "sha512" {
		return false
	}
	want, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	sum := sha512.Sum512(data)
	return base64.StdEncoding.EncodeToString(sum[:]) == base64.StdEncoding.EncodeToString(want)
}

// extractTarball unpacks an npm tarball into dest, stripping the
// leading "package/" component every npm tarball carries.
func extractTarball(file, dest string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(hdr.Name, "package/")
		if name == "" || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(hdr.Mode).Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		}
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ---------- Tailwind standalone ----------

// tailwindBinary downloads (once, into the user cache) the official
// standalone Tailwind CLI for the pinned tailwindcss version, verifying
// it against the sha256sums.txt of the same GitHub release.
func tailwindBinary(root string) (string, error) {
	webDir := filepath.Join(root, "web")
	pkgBytes, err := os.ReadFile(filepath.Join(webDir, "node_modules", "tailwindcss", "package.json"))
	if err != nil {
		return "", fmt.Errorf("tailwindcss not installed: %w", err)
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(pkgBytes, &pkg); err != nil {
		return "", err
	}
	asset, err := tailwindAsset()
	if err != nil {
		return "", err
	}
	cache, err := cacheDir()
	if err != nil {
		return "", err
	}
	bin := filepath.Join(cache, "tailwindcss-"+pkg.Version+"-"+asset)
	if fileExists(bin) {
		return bin, nil
	}
	base := "https://github.com/tailwindlabs/tailwindcss/releases/download/v" + pkg.Version
	client := &http.Client{Timeout: 5 * time.Minute}
	sums, err := fetchText(client, base+"/sha256sums.txt")
	if err != nil {
		return "", fmt.Errorf("tailwind checksums: %w", err)
	}
	var want string
	for _, line := range strings.Split(sums, "\n") {
		if strings.HasSuffix(line, " ./"+asset) || strings.HasSuffix(line, "  "+asset) {
			want = strings.Fields(line)[0]
		}
	}
	if want == "" {
		return "", fmt.Errorf("no checksum for %s in tailwind v%s release", asset, pkg.Version)
	}
	resp, err := client.Get(base + "/" + asset)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download tailwind %s: HTTP %d", asset, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if got := sha256Hex(data); got != want {
		return "", fmt.Errorf("tailwind %s checksum mismatch (got %s, want %s)", asset, got, want)
	}
	if err := os.WriteFile(bin, data, 0o755); err != nil {
		return "", err
	}
	fmt.Fprintf(os.Stderr, "webbuild: tailwindcss %s standalone installed in cache\n", pkg.Version)
	return bin, nil
}

func tailwindAsset() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64":
		return "tailwindcss-linux-x64", nil
	case "linux/arm64":
		return "tailwindcss-linux-arm64", nil
	case "darwin/amd64":
		return "tailwindcss-macos-x64", nil
	case "darwin/arm64":
		return "tailwindcss-macos-arm64", nil
	case "windows/amd64":
		return "tailwindcss-windows-x64.exe", nil
	}
	return "", fmt.Errorf("no tailwind standalone binary for %s/%s", runtime.GOOS, runtime.GOARCH)
}

func fetchText(client *http.Client, url string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	return string(data), err
}

// ---------- build ----------

func build(root string) error {
	webDir := filepath.Join(root, "web")
	if err := installPackages(root); err != nil {
		return err
	}
	tailwind, err := tailwindBinary(root)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "termfy-webbuild-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	compiledCSS := filepath.Join(tmp, "app.css")
	cmd := exec.Command(tailwind, "-i", filepath.Join("styles", "app.css"), "-o", compiledCSS, "--minify")
	cmd.Dir = webDir
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tailwind: %w", err)
	}

	// Two builds with one entry each: a shared build would root the
	// output tree at the lowest common ancestor of web/ and the temp
	// dir and bury the files under nested paths.
	buildOne := func(entry string) api.BuildResult {
		return api.Build(api.BuildOptions{
			EntryPoints:       []string{entry},
			Outdir:            filepath.Join(tmp, "assets"),
			Bundle:            true,
			Splitting:         true,
			Format:            api.FormatESModule,
			Platform:          api.PlatformBrowser,
			MinifyWhitespace:  true,
			MinifyIdentifiers: true,
			MinifySyntax:      true,
			EntryNames:        "[name]-[hash]",
			ChunkNames:        "[name]-[hash]",
			AssetNames:        "[name]-[hash]",
			PublicPath:        "/assets/",
			JSX:               api.JSXAutomatic,
			Define:            map[string]string{"process.env.NODE_ENV": `"production"`},
			Loader: map[string]api.Loader{
				".svg": api.LoaderFile,
				".png": api.LoaderFile,
			},
			LogLevel: api.LogLevelWarning,
		})
	}
	// The Go API returns the bundle in memory (Write defaults to
	// false); write every output file into dist/assets by basename.
	dist := filepath.Join(root, "internal", "web", "dist")
	if err := os.RemoveAll(dist); err != nil {
		return err
	}
	distAssets := filepath.Join(dist, "assets")
	if err := os.MkdirAll(distAssets, 0o755); err != nil {
		return err
	}
	var jsEntry, cssEntry string
	for _, entry := range []string{filepath.Join(webDir, "main.tsx"), compiledCSS} {
		result := buildOne(entry)
		if len(result.Errors) > 0 {
			return fmt.Errorf("esbuild: %s", result.Errors[0].Text)
		}
		for _, out := range result.OutputFiles {
			name := filepath.Base(out.Path)
			if err := os.WriteFile(filepath.Join(distAssets, name), out.Contents, 0o644); err != nil {
				return err
			}
			switch {
			case strings.HasPrefix(name, "main-") && strings.HasSuffix(name, ".js"):
				jsEntry = name
			case strings.HasPrefix(name, "app-") && strings.HasSuffix(name, ".css"):
				cssEntry = name
			}
		}
	}
	if jsEntry == "" || cssEntry == "" {
		return fmt.Errorf("esbuild did not produce the main JS and CSS entries")
	}

	// Brand icons keep content-hashed names, like the previous build.
	iconNames := map[string]string{}
	for _, name := range []string{"icon.svg", "icon-32.png", "icon-180.png"} {
		data, err := os.ReadFile(filepath.Join(webDir, "brand", name))
		if err != nil {
			return err
		}
		ext := filepath.Ext(name)
		hashed := strings.TrimSuffix(name, ext) + "-" + sha256Hex(data)[:8] + ext
		if err := os.WriteFile(filepath.Join(distAssets, hashed), data, 0o644); err != nil {
			return err
		}
		iconNames[name] = hashed
	}

	sourceHash, err := sourceHash(webDir)
	if err != nil {
		return err
	}
	indexBytes, err := os.ReadFile(filepath.Join(webDir, "index.html"))
	if err != nil {
		return err
	}
	index := string(indexBytes)
	index = strings.Replace(index, `href="./styles/app.css"`, `href="/assets/`+cssEntry+`"`, 1)
	index = strings.Replace(index, `src="./main.tsx"`, `src="/assets/`+jsEntry+`"`, 1)
	for name, hashed := range iconNames {
		index = strings.ReplaceAll(index, `href="./brand/`+name+`"`, `href="/assets/`+hashed+`"`)
	}
	if !strings.Contains(index, `name="web-source-hash"`) || strings.Contains(index, `href="./styles/app.css"`) || strings.Contains(index, `src="./main.tsx"`) {
		return fmt.Errorf("index.html lost a marker while assembling dist (check the stylesheet, script and hash meta)")
	}
	index = replaceStamp(index, sourceHash)
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(index), 0o644); err != nil {
		return err
	}

	files, _ := filepath.Glob(filepath.Join(distAssets, "*"))
	fmt.Fprintf(os.Stderr, "web build: %d files in internal/web/dist (source hash %s)\n", len(files)+1, sourceHash[:12])
	return nil
}

func replaceStamp(index, hash string) string {
	const marker = `<meta name="web-source-hash" content="`
	i := strings.Index(index, marker)
	if i < 0 {
		return index
	}
	rest := index[i+len(marker):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return index
	}
	return index[:i+len(marker)] + hash + rest[end:]
}

// sourceHash mirrors internal/web.SourceHash: every file under web/
// except node_modules/, tests/ and the root package.json, in sorted
// relative-path order, each fed to SHA-256 as "<path>\0<bytes>\0".
// It lives here because internal/web embeds dist/, which does not
// exist while webbuild is creating it.
func sourceHash(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Name() == "node_modules" || entry.Name() == "tests" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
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

// ---------- tests ----------

// runTests bundles web/tests/*.test.ts with esbuild (aliasing bun:test
// to the local shim over node:test) and runs them with node --test.
func runTests(root string) error {
	webDir := filepath.Join(root, "web")
	if err := installPackages(root); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "termfy-webtest-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var entries []string
	files, _ := filepath.Glob(filepath.Join(webDir, "tests", "*.test.ts"))
	for _, f := range files {
		entries = append(entries, f)
	}
	if len(entries) == 0 {
		return fmt.Errorf("no tests under web/tests")
	}
	result := api.Build(api.BuildOptions{
		EntryPoints: entries,
		Outdir:      tmp,
		Bundle:      true,
		Format:      api.FormatESModule,
		Platform:    api.PlatformNode,
		JSX:         api.JSXAutomatic,
		Alias:       map[string]string{"bun:test": filepath.Join(webDir, "tests", "buntest.mjs")},
		LogLevel:    api.LogLevelWarning,
	})
	if len(result.Errors) > 0 {
		return fmt.Errorf("esbuild: %s", result.Errors[0].Text)
	}
	// Write the in-memory bundles to disk for node --test.
	var bundles []string
	for _, out := range result.OutputFiles {
		dest := filepath.Join(tmp, filepath.Base(out.Path))
		if err := os.WriteFile(dest, out.Contents, 0o644); err != nil {
			return err
		}
		bundles = append(bundles, dest)
	}
	cmd := exec.Command("node", append([]string{"--test"}, bundles...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("node --test: %w", err)
	}
	return nil
}
