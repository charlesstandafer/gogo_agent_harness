package registry

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// InstallMethod describes how an agent is or can be installed/invoked on the host.
type InstallMethod string

const (
	InstallMethodBinary InstallMethod = "binary"
	InstallMethodNPX    InstallMethod = "npx"
	InstallMethodUVX    InstallMethod = "uvx"
	InstallMethodManual InstallMethod = "manual"
)

// InstallStatus describes the local installation and readiness state of a registry agent.
type InstallStatus struct {
	AgentID       string        `json:"agentId"`
	Installed     bool          `json:"installed"`
	Installable   bool          `json:"installable"`
	Method        InstallMethod `json:"method"`
	BinaryName    string        `json:"binaryName,omitempty"`
	InstalledPath string        `json:"installedPath,omitempty"`
	Command       string        `json:"command,omitempty"`
	Args          []string      `json:"args,omitempty"`
	Message       string        `json:"message,omitempty"`
}

// InstallResult contains details of a completed agent installation.
type InstallResult struct {
	Agent         Agent         `json:"agent"`
	Status        InstallStatus `json:"status"`
	InstalledPath string        `json:"installedPath"`
	TargetDir     string        `json:"targetDir"`
}

// Installer manages local installation and CLI discovery of ACP registry agents.
type Installer struct {
	client     *Client
	httpClient *http.Client
	targetDir  string
	platform   string
	lookPath   func(file string) (string, error)
}

// InstallerOption configures an Installer instance.
type InstallerOption func(*Installer)

// WithTargetDir sets the directory where agent binaries are installed and checked first.
// Defaults to ~/.local/bin if not specified.
func WithTargetDir(dir string) InstallerOption {
	return func(in *Installer) {
		if dir != "" {
			in.targetDir = dir
		}
	}
}

// WithRegistryClient sets the registry client used when resolving agents by query.
func WithRegistryClient(client *Client) InstallerOption {
	return func(in *Installer) {
		if client != nil {
			in.client = client
		}
	}
}

// WithInstallerHTTPClient sets the HTTP client used to download binary archives.
func WithInstallerHTTPClient(hc *http.Client) InstallerOption {
	return func(in *Installer) {
		if hc != nil {
			in.httpClient = hc
		}
	}
}

// WithPlatform overrides the host platform key (e.g., "windows-x86_64", "linux-x86_64").
// Useful for cross-platform testing.
func WithPlatform(platformKey string) InstallerOption {
	return func(in *Installer) {
		if platformKey != "" {
			in.platform = platformKey
		}
	}
}

// WithLookPath overrides exec.LookPath for deterministic testing of host PATH discovery.
func WithLookPath(fn func(file string) (string, error)) InstallerOption {
	return func(in *Installer) {
		if fn != nil {
			in.lookPath = fn
		}
	}
}

// DefaultTargetDir returns the default installation directory (~/.local/bin).
func DefaultTargetDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determine user home directory: %w", err)
	}
	return filepath.Join(home, ".local", "bin"), nil
}

// NewInstaller creates a new ACP agent Installer and CLI checker.
func NewInstaller(opts ...InstallerOption) *Installer {
	targetDir, _ := DefaultTargetDir()
	in := &Installer{
		client: NewClient(),
		httpClient: &http.Client{
			Timeout: 2 * time.Minute,
		},
		targetDir: targetDir,
		platform:  CurrentPlatformKey(),
		lookPath:  exec.LookPath,
	}
	for _, opt := range opts {
		opt(in)
	}
	return in
}

// TargetDir returns the directory where binaries are installed.
func (in *Installer) TargetDir() string {
	return in.targetDir
}

// Platform returns the configured platform key used for binary resolution.
func (in *Installer) Platform() string {
	return in.platform
}

// CheckAgent inspects the local filesystem (TargetDir) and system PATH strictly using
// the agent's declared registry distribution metadata to determine whether its CLI is
// installed and whether a binary archive can be installed for the host platform.
func (in *Installer) CheckAgent(agent Agent) InstallStatus {
	status := InstallStatus{
		AgentID: agent.ID,
		Method:  InstallMethodManual,
	}

	// 1. Check declared binary distribution for the target platform
	if dist, ok := agent.GetBinaryDistribution(in.platform); ok {
		cmdBase := executableBaseName(dist.Cmd)
		status.Method = InstallMethodBinary
		status.BinaryName = cmdBase
		status.Installable = dist.Archive != ""
		status.Args = dist.Args

		if resolved, found := in.locateExecutable(cmdBase); found {
			status.Installed = true
			status.InstalledPath = resolved
			status.Command = resolved
			status.Message = fmt.Sprintf("installed at %s", resolved)
			return status
		}

		if status.Installable {
			status.Message = fmt.Sprintf("binary available for %s (not installed)", in.platform)
			return status
		}
	}

	// 2. Check NPX distribution if declared
	if pkg, args, _, ok := agent.GetNPXDistribution(); ok {
		status.Method = InstallMethodNPX
		status.Command = "npx"
		status.Args = append([]string{"-y", pkg}, args...)
		if npxPath, found := in.locateExecutable("npx"); found {
			status.Message = fmt.Sprintf("runnable via npx (%s)", npxPath)
		} else {
			status.Message = "requires npx (Node.js not found on PATH)"
		}
		return status
	}

	// 3. Check UVX distribution if declared
	if pkg, args, _, ok := agent.GetUVXDistribution(); ok {
		status.Method = InstallMethodUVX
		status.Command = "uvx"
		status.Args = append([]string{pkg}, args...)
		if uvxPath, found := in.locateExecutable("uvx"); found {
			status.Message = fmt.Sprintf("runnable via uvx (%s)", uvxPath)
		} else {
			status.Message = "requires uvx (uv not found on PATH)"
		}
		return status
	}

	status.Message = fmt.Sprintf("no binary distribution for %s", in.platform)
	return status
}

// CheckAll inspects installation status for a slice of agents and returns a map keyed by Agent.ID.
func (in *Installer) CheckAll(agents []Agent) map[string]InstallStatus {
	results := make(map[string]InstallStatus, len(agents))
	for _, a := range agents {
		results[a.ID] = in.CheckAgent(a)
	}
	return results
}

func (in *Installer) locateExecutable(name string) (string, bool) {
	if name == "" {
		return "", false
	}

	names := executableVariants(name, in.platform)

	// 1. Check TargetDir first
	if in.targetDir != "" {
		for _, candidate := range names {
			full := filepath.Join(in.targetDir, candidate)
			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				return full, true
			}
		}
	}

	// 2. Check system PATH via lookPath
	if in.lookPath != nil {
		for _, candidate := range names {
			if path, err := in.lookPath(candidate); err == nil && path != "" {
				return path, true
			}
		}
	}

	return "", false
}

func executableBaseName(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	cmd = strings.TrimPrefix(cmd, "./")
	cmd = strings.TrimPrefix(cmd, ".\\")
	if idx := strings.LastIndexAny(cmd, `/\`); idx >= 0 {
		cmd = cmd[idx+1:]
	}
	return cmd
}

func executableVariants(base, platformKey string) []string {
	isWin := strings.HasPrefix(platformKey, "windows") || (platformKey == "" && runtime.GOOS == "windows")
	if !isWin {
		return []string{base}
	}
	lower := strings.ToLower(base)
	if strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".cmd") || strings.HasSuffix(lower, ".bat") {
		return []string{base}
	}
	return []string{base + ".exe", base + ".cmd", base}
}

// InstallByID fetches the registry, locates the agent matching agentQuery, and installs its binary.
func (in *Installer) InstallByID(ctx context.Context, agentQuery string) (*InstallResult, error) {
	if in.client == nil {
		return nil, fmt.Errorf("registry client is not configured")
	}
	reg, err := in.client.Fetch(ctx)
	if err != nil {
		return nil, fmt.Errorf("retrieve ACP registry: %w", err)
	}
	agent := reg.FindAgent(agentQuery)
	if agent == nil {
		return nil, fmt.Errorf("%w: %q", ErrAgentNotFound, agentQuery)
	}
	return in.Install(ctx, *agent)
}

// Install downloads, extracts, and installs the binary distribution for the given Agent into TargetDir.
func (in *Installer) Install(ctx context.Context, agent Agent) (*InstallResult, error) {
	targetDir := in.targetDir
	if targetDir == "" {
		var err error
		targetDir, err = DefaultTargetDir()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, fmt.Errorf("create target install directory %s: %w", targetDir, err)
	}

	dist, ok := agent.GetBinaryDistribution(in.platform)
	if !ok || dist.Archive == "" {
		return nil, fmt.Errorf("%w: agent %q on %s", ErrPlatformNotSupported, agent.ID, in.platform)
	}

	tmpArchive, err := os.CreateTemp("", "acp-install-*")
	if err != nil {
		return nil, fmt.Errorf("create temp archive file: %w", err)
	}
	tmpPath := tmpArchive.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dist.Archive, nil)
	if err != nil {
		_ = tmpArchive.Close()
		return nil, fmt.Errorf("create archive download request: %w", err)
	}
	req.Header.Set("User-Agent", "gogo-agent-harness-installer/1.0 (ACP Go SDK)")

	resp, err := in.httpClient.Do(req)
	if err != nil {
		_ = tmpArchive.Close()
		return nil, fmt.Errorf("download archive from %s: %w", dist.Archive, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		_ = tmpArchive.Close()
		return nil, fmt.Errorf("download from %s failed with HTTP %d", dist.Archive, resp.StatusCode)
	}

	if _, err := io.Copy(tmpArchive, resp.Body); err != nil {
		_ = tmpArchive.Close()
		return nil, fmt.Errorf("save archive content: %w", err)
	}
	if err := tmpArchive.Close(); err != nil {
		return nil, fmt.Errorf("close temp archive: %w", err)
	}

	archiveLower := strings.ToLower(dist.Archive)
	if qIdx := strings.IndexByte(archiveLower, '?'); qIdx >= 0 {
		archiveLower = archiveLower[:qIdx]
	}

	cmdBase := executableBaseName(dist.Cmd)

	switch {
	case strings.HasSuffix(archiveLower, ".zip"):
		if err := extractZip(tmpPath, targetDir); err != nil {
			return nil, err
		}
	case strings.HasSuffix(archiveLower, ".tar.gz") || strings.HasSuffix(archiveLower, ".tgz"):
		if err := extractTarGz(tmpPath, targetDir); err != nil {
			return nil, err
		}
	default:
		if zipErr := extractZip(tmpPath, targetDir); zipErr != nil {
			if tarErr := extractTarGz(tmpPath, targetDir); tarErr != nil {
				if cmdBase == "" {
					return nil, fmt.Errorf("%w: %s", ErrUnsupportedArchive, dist.Archive)
				}
				if copyErr := copyRawBinary(tmpPath, filepath.Join(targetDir, cmdBase)); copyErr != nil {
					return nil, fmt.Errorf("%w: %s (%v)", ErrUnsupportedArchive, dist.Archive, zipErr)
				}
			}
		}
	}

	installedBin, found := in.locateExecutableInDir(targetDir, cmdBase)
	if !found {
		return nil, fmt.Errorf("%w: %s in %s", ErrBinaryNotFound, cmdBase, targetDir)
	}
	_ = os.Chmod(installedBin, 0o755)

	status := in.CheckAgent(agent)
	if !status.Installed {
		status.Installed = true
		status.InstalledPath = installedBin
		status.Command = installedBin
		status.BinaryName = filepath.Base(installedBin)
		status.Message = fmt.Sprintf("installed at %s", installedBin)
	}

	return &InstallResult{
		Agent:         agent,
		Status:        status,
		InstalledPath: installedBin,
		TargetDir:     targetDir,
	}, nil
}

func (in *Installer) locateExecutableInDir(dir, cmdBase string) (string, bool) {
	if cmdBase == "" {
		return "", false
	}
	for _, candidate := range executableVariants(cmdBase, in.platform) {
		p := filepath.Join(dir, candidate)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, true
		}
	}
	return "", false
}

func extractZip(archivePath, targetDir string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip archive: %w", err)
	}
	defer func() { _ = zr.Close() }()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		cleanPath := filepath.Clean(f.Name)
		if strings.HasPrefix(cleanPath, "..") {
			continue // Prevent zip slip
		}
		baseName := filepath.Base(cleanPath)
		if baseName == "." || baseName == ".." || baseName == "" {
			continue
		}
		destPath := filepath.Join(targetDir, baseName)

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("read zip entry %s: %w", f.Name, err)
		}

		out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = rc.Close()
			return fmt.Errorf("create extracted file %s: %w", destPath, err)
		}

		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return fmt.Errorf("extract file %s: %w", destPath, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close extracted file %s: %w", destPath, closeErr)
		}
	}
	return nil
}

func extractTarGz(archivePath, targetDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open tar.gz archive: %w", err)
	}
	defer func() { _ = f.Close() }()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry: %w", err)
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}

		cleanPath := filepath.Clean(hdr.Name)
		if strings.HasPrefix(cleanPath, "..") {
			continue
		}
		baseName := filepath.Base(cleanPath)
		if baseName == "." || baseName == ".." || baseName == "" {
			continue
		}
		destPath := filepath.Join(targetDir, baseName)

		out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return fmt.Errorf("create extracted file %s: %w", destPath, err)
		}

		_, copyErr := io.Copy(out, tr)
		closeErr := out.Close()
		if copyErr != nil {
			return fmt.Errorf("extract file %s: %w", destPath, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close extracted file %s: %w", destPath, closeErr)
		}
	}
	return nil
}

func copyRawBinary(srcPath, destPath string) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
