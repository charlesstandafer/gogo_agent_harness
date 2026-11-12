package registry

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Registry represents the top-level ACP Registry response.
type Registry struct {
	Version string  `json:"version"`
	Agents  []Agent `json:"agents"`
}

// Agent represents an individual agent registered in the ACP registry.
type Agent struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	Version      string                 `json:"version"`
	Description  string                 `json:"description"`
	Repository   string                 `json:"repository,omitempty"`
	Website      string                 `json:"website,omitempty"`
	Authors      []string               `json:"authors,omitempty"`
	License      string                 `json:"license,omitempty"`
	LicenseURL   string                 `json:"license_url,omitempty"`
	Icon         string                 `json:"icon,omitempty"`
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

// DistributionTypes returns list of distribution channels available (binary, npx, uvx, etc.).
func (a Agent) DistributionTypes() []string {
	if len(a.Distribution) == 0 {
		return []string{"none"}
	}
	var types []string
	for k := range a.Distribution {
		types = append(types, k)
	}
	return types
}

// DistributionSummary returns formatted string of available distributions.
func (a Agent) DistributionSummary() string {
	types := a.DistributionTypes()
	if len(types) == 0 {
		return "manual"
	}
	return strings.Join(types, ", ")
}

// GetNPXDistribution extracts NPX distribution details if present.
func (a Agent) GetNPXDistribution() (pkg string, args []string, env map[string]string, ok bool) {
	raw, found := a.Distribution["npx"]
	if !found {
		return "", nil, nil, false
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		return "", nil, nil, false
	}
	var npx struct {
		Package string            `json:"package"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	}
	if err := json.Unmarshal(bytes, &npx); err != nil {
		return "", nil, nil, false
	}
	return npx.Package, npx.Args, npx.Env, true
}

// GetBinaryPlatforms returns list of supported OS/arch targets if binary distribution exists.
func (a Agent) GetBinaryPlatforms() []string {
	raw, found := a.Distribution["binary"]
	if !found {
		return nil
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var targets map[string]any
	if err := json.Unmarshal(bytes, &targets); err != nil {
		return nil
	}
	var platforms []string
	for p := range targets {
		platforms = append(platforms, p)
	}
	return platforms
}

// RunCommandHint returns an actionable command to execute or test this agent.
func (a Agent) RunCommandHint() string {
	if pkg, args, _, ok := a.GetNPXDistribution(); ok {
		if len(args) > 0 {
			return fmt.Sprintf("npx -y %s %s", pkg, strings.Join(args, " "))
		}
		return fmt.Sprintf("npx -y %s", pkg)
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
