// System label shown in the header: the Linux distribution's display name,
// macOS, Windows or the platform name.
package tui

import (
	"os"
	"regexp"
	"runtime"
	"strings"
)

// SystemLabel returns the display name of the system. read is injectable for
// tests; nil reads the file system.
func SystemLabel(goos string, read func(string) (string, error)) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
	default:
		return goos
	}
	if read == nil {
		read = func(p string) (string, error) {
			b, err := os.ReadFile(p)
			return string(b), err
		}
	}
	for _, path := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		text, err := read(path)
		if err != nil {
			continue
		}
		for _, field := range []string{"PRETTY_NAME", "NAME"} {
			m := regexp.MustCompile(`(?m)^` + field + `=(.*)$`).FindStringSubmatch(text)
			if m == nil {
				continue
			}
			v := strings.TrimSpace(m[1])
			if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
				v = v[1 : len(v)-1]
			}
			v = regexp.MustCompile(`\\(["\\$`+"`"+`])`).ReplaceAllString(v, "$1")
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		}
	}
	return "Linux"
}

// CurrentSystemLabel returns SystemLabel for the running system.
func CurrentSystemLabel() string { return SystemLabel(runtime.GOOS, nil) }
