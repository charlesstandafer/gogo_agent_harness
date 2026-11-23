package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"sort"
	"strings"
)

// DefaultRegistryURL is the official public CDN endpoint for the ACP Agent Registry.
const DefaultRegistryURL = "https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json"

// Sentinel errors for registry lookup and installation operations.
var (
	ErrAgentNotFound        = errors.New("agent not found in ACP registry")
	ErrPlatformNotSupported = errors.New("agent has no binary distribution for platform")
	ErrUnsupportedArchive   = errors.New("unsupported archive format")
	ErrBinaryNotFound       = errors.New("installed binary not found after extraction")
)

// Registry represents the top-level payload from the ACP registry CDN.
type Registry struct {
	Version string  `json:"version"`
	Agents  []Agent `json:"agents"`
}

// FindAgent locates an agent in the registry by exact ID, exact name, or substring alias.
func (r *Registry) FindAgent(query string) *Agent {
	if r == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	for i := range r.Agents {
		a := &r.Agents[i]
		if strings.ToLower(a.ID) == q || strings.ToLower(a.Name) == q {
			return a
		}
	}
	for i := range r.Agents {
		a := &r.Agents[i]
		idLower := strings.ToLower(a.ID)
		if strings.Contains(idLower, q) || strings.Contains(q, idLower) {
			return a
		}
	}
	return nil
}

// PlatformBinary holds the binary distribution details for a specific OS/architecture target.
type PlatformBinary struct {
	Archive string            `json:"archive"`
	Cmd     string            `json:"cmd"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// PackageDistribution holds distribution metadata for package runners such as npx or uvx.
type PackageDistribution struct {
	Package string            `json:"package"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// Agent represents an individual agent registered in the ACP registry.
type Agent struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Version      string         `json:"version"`
	Description  string         `json:"description,omitempty"`
	Repository   string         `json:"repository,omitempty"`
	Website      string         `json:"website,omitempty"`
	Authors      []string       `json:"authors,omitempty"`
	License      string         `json:"license,omitempty"`
	LicenseURL   string         `json:"license_url,omitempty"`
	Icon         string         `json:"icon,omitempty"`
	Distribution map[string]any `json:"distribution,omitempty"`
}

// AuthorsSummary returns a friendly comma-separated list of authors.
func (a Agent) AuthorsSummary() string {
	if len(a.Authors) == 0 {
		return "Community"
	}
	return strings.Join(a.Authors, ", ")
}

// LicenseDisplay returns a badge-friendly license string.
func (a Agent) LicenseDisplay() string {
	if a.License == "" {
		return "N/A"
	}
	return a.License
}

// DistributionTypes returns a deterministically ordered list of distribution channels available (e.g., binary, npx, uvx).
func (a Agent) DistributionTypes() []string {
	if len(a.Distribution) == 0 {
		return []string{"none"}
	}
	types := make([]string, 0, len(a.Distribution))
	for k := range a.Distribution {
		types = append(types, k)
	}
	sort.Slice(types, func(i, j int) bool {
		// Prioritize binary, then npx, then alphabetical.
		order := func(s string) int {
			switch s {
			case "binary":
				return 0
			case "npx":
				return 1
			case "uvx":
				return 2
			default:
				return 3
			}
		}
		oi, oj := order(types[i]), order(types[j])
		if oi != oj {
			return oi < oj
		}
		return types[i] < types[j]
	})
	return types
}

// DistributionSummary returns a formatted string of available distributions.
func (a Agent) DistributionSummary() string {
	types := a.DistributionTypes()
	if len(types) == 0 {
		return "manual"
	}
	return strings.Join(types, ", ")
}

// GetNPXDistribution extracts NPX distribution details if present.
func (a Agent) GetNPXDistribution() (pkg string, args []string, env map[string]string, ok bool) {
	dist, ok := a.getPackageDistribution("npx")
	if !ok {
		return "", nil, nil, false
	}
	return dist.Package, dist.Args, dist.Env, true
}

// GetUVXDistribution extracts UVX distribution details if present.
func (a Agent) GetUVXDistribution() (pkg string, args []string, env map[string]string, ok bool) {
	dist, ok := a.getPackageDistribution("uvx")
	if !ok {
		return "", nil, nil, false
	}
	return dist.Package, dist.Args, dist.Env, true
}

func (a Agent) getPackageDistribution(key string) (PackageDistribution, bool) {
	raw, found := a.Distribution[key]
	if !found || raw == nil {
		return PackageDistribution{}, false
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		return PackageDistribution{}, false
	}
	var pd PackageDistribution
	if err := json.Unmarshal(bytes, &pd); err != nil || pd.Package == "" {
		return PackageDistribution{}, false
	}
	return pd, true
}

// GetBinaryMap extracts the map of platform keys to PlatformBinary descriptors.
func (a Agent) GetBinaryMap() (map[string]PlatformBinary, bool) {
	raw, found := a.Distribution["binary"]
	if !found || raw == nil {
		return nil, false
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		return nil, false
	}
	var targets map[string]PlatformBinary
	if err := json.Unmarshal(bytes, &targets); err != nil || len(targets) == 0 {
		return nil, false
	}
	return targets, true
}

// GetBinaryDistribution returns the PlatformBinary for the given platform key (or CurrentPlatformKey() if empty).
func (a Agent) GetBinaryDistribution(platformKey string) (PlatformBinary, bool) {
	if platformKey == "" {
		platformKey = CurrentPlatformKey()
	}
	targets, ok := a.GetBinaryMap()
	if !ok {
		return PlatformBinary{}, false
	}
	if dist, found := targets[platformKey]; found {
		return dist, true
	}
	// Handle darwin-x86_64 vs darwin-x64 alias in some registry entries
	if platformKey == "darwin-x64" {
		if dist, found := targets["darwin-x86_64"]; found {
			return dist, true
		}
	} else if platformKey == "darwin-x86_64" {
		if dist, found := targets["darwin-x64"]; found {
			return dist, true
		}
	}
	return PlatformBinary{}, false
}

// GetBinaryPlatforms returns a sorted list of supported OS/arch targets if binary distribution exists.
func (a Agent) GetBinaryPlatforms() []string {
	targets, ok := a.GetBinaryMap()
	if !ok {
		return nil
	}
	platforms := make([]string, 0, len(targets))
	for p := range targets {
		platforms = append(platforms, p)
	}
	sort.Strings(platforms)
	return platforms
}

// CanInstallBinary reports whether the agent provides a downloadable binary archive for the current host platform.
func (a Agent) CanInstallBinary() bool {
	dist, ok := a.GetBinaryDistribution(CurrentPlatformKey())
	return ok && dist.Archive != ""
}

// RunCommandHint returns an actionable command to execute or test this agent.
func (a Agent) RunCommandHint() string {
	if dist, ok := a.GetBinaryDistribution(CurrentPlatformKey()); ok && dist.Cmd != "" {
		if len(dist.Args) > 0 {
			return fmt.Sprintf("%s %s", dist.Cmd, strings.Join(dist.Args, " "))
		}
		return dist.Cmd
	}
	if pkg, args, _, ok := a.GetNPXDistribution(); ok {
		if len(args) > 0 {
			return fmt.Sprintf("npx -y %s %s", pkg, strings.Join(args, " "))
		}
		return fmt.Sprintf("npx -y %s", pkg)
	}
	if pkg, args, _, ok := a.GetUVXDistribution(); ok {
		if len(args) > 0 {
			return fmt.Sprintf("uvx %s %s", pkg, strings.Join(args, " "))
		}
		return fmt.Sprintf("uvx %s", pkg)
	}
	platforms := a.GetBinaryPlatforms()
	if len(platforms) > 0 {
		return fmt.Sprintf("Binary release available for %d platform(s)", len(platforms))
	}
	if a.Website != "" {
		return a.Website
	}
	if a.Repository != "" {
		return a.Repository
	}
	return "See documentation"
}

// MatchesFilter checks if the agent matches a case-insensitive search string.
func (a Agent) MatchesFilter(query string) bool {
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(a.Name), q) {
		return true
	}
	if strings.Contains(strings.ToLower(a.ID), q) {
		return true
	}
	if strings.Contains(strings.ToLower(a.Description), q) {
		return true
	}
	for _, author := range a.Authors {
		if strings.Contains(strings.ToLower(author), q) {
			return true
		}
	}
	for _, dt := range a.DistributionTypes() {
		if strings.Contains(strings.ToLower(dt), q) {
			return true
		}
	}
	return false
}

// CurrentPlatformKey returns the registry platform string for the host OS and architecture.
func CurrentPlatformKey() string {
	return PlatformKeyFor(runtime.GOOS, runtime.GOARCH)
}

// PlatformKeyFor returns the registry platform key for a given GOOS and GOARCH pair.
func PlatformKeyFor(goos, goarch string) string {
	switch goos {
	case "linux":
		if goarch == "amd64" {
			return "linux-x86_64"
		}
		if goarch == "arm64" {
			return "linux-aarch64"
		}
		return "linux-" + goarch
	case "darwin":
		if goarch == "arm64" {
			return "darwin-aarch64"
		}
		if goarch == "amd64" {
			return "darwin-x64"
		}
		return "darwin-" + goarch
	case "windows":
		if goarch == "amd64" {
			return "windows-x86_64"
		}
		if goarch == "arm64" {
			return "windows-aarch64"
		}
		return "windows-" + goarch
	default:
		return fmt.Sprintf("%s-%s", goos, goarch)
	}
}

