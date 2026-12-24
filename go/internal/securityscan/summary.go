package securityscan

import (
	"os"
	"strconv"
	"strings"
	"time"
)

func certDate(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC().Format("2006-01-02")
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().Format("2006-01-02")
	}
	return s
}

func isRunning(state string) bool {
	return strings.EqualFold(strings.TrimSpace(state), "Running")
}

func outsideWindows(path string) bool {
	p := strings.TrimSpace(path)
	if p == "" {
		return false
	}
	p = strings.TrimPrefix(p, `\??\`)
	p = strings.ReplaceAll(p, "/", `\`)
	root := strings.TrimRight(strings.TrimSpace(os.Getenv("SystemRoot")), `\`)
	if root == "" {
		root = `C:\Windows`
	}
	lp, lr := strings.ToLower(p), strings.ToLower(root)
	if lp == lr || strings.HasPrefix(lp, lr+`\`) {
		return false
	}
	if strings.HasPrefix(lp, `\systemroot\`) {
		return false
	}
	return true
}

func Summarize(r *Report) {
	sum := Summary{}
	for _, s := range r.Services {
		sum.Services++
		if isRunning(s.State) {
			sum.RunningServices++
		}
		if outsideWindows(s.PathName) {
			sum.ServicesOutsideWindows++
		}
	}
	for _, d := range r.Drivers {
		sum.Drivers++
		if isRunning(d.State) {
			sum.RunningDrivers++
		}
		if outsideWindows(d.PathName) {
			sum.DriversOutsideWindows++
		}
	}
	uniqueThumbs := make(map[string]struct{})
	for _, c := range r.Certificates {
		sum.RootCertificates++
		if c.Thumbprint != "" {
			uniqueThumbs[strings.ToUpper(strings.TrimSpace(c.Thumbprint))] = struct{}{}
		}
		if c.Store == "CurrentUser" {
			sum.UserRootCertificates++
		} else if c.Store == "LocalMachine" {
			sum.MachineRootCertificates++
		}
		if len(c.NotAfter) >= 4 {
			if y, err := strconv.Atoi(c.NotAfter[:4]); err == nil && y >= 2050 {
				sum.LongLivedRootCertificates++
			}
		}
	}
	sum.UniqueRootCertificates = len(uniqueThumbs)
	for _, e := range r.Endpoints {
		switch {
		case e.Protocol == "UDP":
			sum.UDPEndpoints++
		case e.State == "LISTENING":
			sum.TCPListeners++
		case e.State == "ESTABLISHED":
			sum.TCPConnections++
		default:
			sum.TCPOtherStates++
		}
		if e.PathStatus != "ok" && e.PathStatus != "" {
			sum.UnknownProcessPaths++
		}
	}
	r.Summary = sum
}

// extractExecutablePath returns the executable part of a Windows service
// command line without arguments. It deliberately does not split on spaces
// naively: quoted paths, unquoted paths containing spaces and \??\ prefixes
// are all common. If a path cannot be isolated with confidence it returns
// ok=false; callers must not store the raw command line in that case.
func extractExecutablePath(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	s = strings.TrimPrefix(s, `\??\`)
	if strings.HasPrefix(s, `"`) {
		rest := s[1:]
		i := strings.IndexByte(rest, '"')
		if i <= 0 {
			return "", false
		}
		path := strings.TrimSpace(rest[:i])
		if path == "" {
			return "", false
		}
		return strings.TrimPrefix(path, `\??\`), true
	}
	lower := strings.ToLower(s)
	// Find the earliest executable extension that ends at a token boundary.
	// Extension priority must not override position: in
	// `C:\tools\run.cmd --token=SECRET C:\tools\helper.exe` the .exe is
	// inside an argument, so taking the earliest boundary (.cmd) is required.
	best := -1
	for _, ext := range []string{".exe", ".sys", ".com", ".bat", ".cmd"} {
		offset := 0
		for {
			i := strings.Index(lower[offset:], ext)
			if i < 0 {
				break
			}
			end := offset + i + len(ext)
			if end == len(s) || s[end] == ' ' || s[end] == '\t' || s[end] == ',' || s[end] == '"' {
				if best == -1 || end < best {
					best = end
				}
				break
			}
			offset = end
		}
	}
	if best > 0 {
		path := strings.TrimSpace(s[:best])
		if path == "" {
			return "", false
		}
		return strings.TrimPrefix(path, `\??\`), true
	}
	if strings.ContainsAny(s, " \t") {
		return "", false
	}
	return s, true
}
