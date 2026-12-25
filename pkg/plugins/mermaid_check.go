package plugins

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func commandVersion(path string) string {
	out, err := exec.Command(path, "--version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// MermaidDependencyInfo provides information about a dependency and installation instructions
type MermaidDependencyInfo struct {
	Mode                string
	IsInstalled         bool
	BinaryPath          string
	InstalledVersion    string
	InstallInstructions string
	FallbackSuggestion  string
}

// checkCLIDependency checks if mmdc (mermaid-cli) is installed
func checkCLIDependency(mmdc string) *MermaidDependencyInfo {
	info := &MermaidDependencyInfo{
		Mode: "cli",
		FallbackSuggestion: `To use client-side rendering instead, change your config:
  [markata-go.mermaid]
  mode = "client"`,
	}

	// Check if mmdc path is provided and exists
	if mmdc != "" {
		if _, err := os.Stat(mmdc); err == nil {
			info.IsInstalled = true
			info.BinaryPath = mmdc
			info.InstalledVersion = commandVersion(mmdc)
			return info
		}
		// Provided path doesn't exist
		info.InstallInstructions = fmt.Sprintf(`mmdc not found at specified path: %s

Check the path and try again, or omit 'mmdc_path' to auto-detect.`, mmdc)
		return info
	}

	// Search for mmdc in PATH
	if path, err := exec.LookPath("mmdc"); err == nil {
		info.IsInstalled = true
		info.BinaryPath = path
		info.InstalledVersion = commandVersion(path)
		return info
	}

	// Not found - provide install instructions
	info.InstallInstructions = `Missing dependency: @mermaid-js/mermaid-cli

Installation instructions:

1. Install Node.js v14+ from https://nodejs.org/
   (Check: node --version)

2. Install mermaid-cli globally:
   npm install -g @mermaid-js/mermaid-cli

3. Verify installation:
   mmdc --version

Or specify the path explicitly in your config:
  [markata-go.mermaid.cli]
  mmdc_path = "/path/to/mmdc"`

	return info
}

// Container images for Chromium rendering. The standard builder image
// (ghcr.io/waylonwalker/markata-builder, alias markata-go-builder) does not
// include a browser; Chromium mode needs the browser-enabled builder.
const (
	browserBuilderImage      = "ghcr.io/waylonwalker/markata-browser-builder"
	browserBuilderImageAlias = "ghcr.io/waylonwalker/markata-go-browser-builder"
	chromiumContainerHint    = "In a markata container, the standard builder image does not include Chromium.\n" +
		"Use " + browserBuilderImage + " (alias " + browserBuilderImageAlias + ") for Chromium mode."
)

// checkChromiumDependency checks if Chrome/Chromium browser is installed
func checkChromiumDependency(browserPath string) *MermaidDependencyInfo {
	info := &MermaidDependencyInfo{
		Mode: "chromium",
		FallbackSuggestion: `To use client-side rendering instead, change your config:
  [markata-go.mermaid]
  mode = "client"`,
	}

	// Check provided path
	if browserPath != "" {
		if verifyBrowser(browserPath) {
			info.IsInstalled = true
			info.BinaryPath = browserPath
			info.InstalledVersion = commandVersion(browserPath)
			return info
		}
		// Provided path doesn't work
		info.InstallInstructions = fmt.Sprintf(`Browser not found or not functional at specified path: %s

Check the path and try again, or omit 'browser_path' to auto-detect.

%s`, browserPath, chromiumContainerHint)
		return info
	}

	// Try common locations for different OSes
	commonPaths := []string{
		// Linux
		"headless-shell",
		"headless_shell",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		// macOS
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		// Windows (unlikely in this context, but include for completeness)
		"C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
		"C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe",
	}

	for _, path := range commonPaths {
		if verifyBrowser(path) {
			info.IsInstalled = true
			info.BinaryPath = path
			info.InstalledVersion = commandVersion(path)
			return info
		}
	}

	// Not found
	info.InstallInstructions = `Missing dependency: Chromium/Chrome browser

Installation instructions depend on your OS:

Linux (Debian/Ubuntu):
  sudo apt-get install chromium-browser

Linux (Fedora/RHEL):
  sudo dnf install chromium

macOS:
  brew install chromium

Windows:
  choco install chromium

Or download from: https://www.chromium.org/getting-involved/download-chromium

Specify the path in your config:
  [markata-go.mermaid.chromium]
  browser_path = "/path/to/chromium"

` + chromiumContainerHint

	return info
}

// verifyBrowser checks that a browser binary exists and is actually executable
// (not just a stub script like Ubuntu's snap redirect).
func verifyBrowser(path string) bool {
	// For relative names (e.g., "headless-shell"), resolve via PATH
	resolved := path
	if !strings.Contains(path, string(os.PathSeparator)) {
		var err error
		resolved, err = exec.LookPath(path)
		if err != nil {
			return false
		}
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return false
	}
	if fi.IsDir() {
		return false
	}
	// Try running --version to verify it's a real browser, not a stub
	noteBrowserLaunch("probe browser " + resolved)
	cmd := exec.Command(resolved, "--version")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	// Should contain "Chromium", "Chrome", or "HeadlessChrome" in version output
	outStr := strings.ToLower(string(out))
	return strings.Contains(outStr, "chrom")
}
