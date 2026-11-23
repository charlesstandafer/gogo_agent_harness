package registry

import (
	sdkreg "github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/registry"
)

// DefaultRegistryURL is the official ACP CDN endpoint for the v1 registry.
const DefaultRegistryURL = sdkreg.DefaultRegistryURL

type (
	Client       = sdkreg.Client
	ClientOption = sdkreg.ClientOption
)

var (
	NewClient      = sdkreg.NewClient
	WithURL        = sdkreg.WithURL
	WithHTTPClient = sdkreg.WithHTTPClient
	WithCacheDir   = sdkreg.WithCacheDir
	WithCacheTTL   = sdkreg.WithCacheTTL
)
