package registry

import (
	sdkreg "github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/registry"
)

// Type aliases delegating to the canonical ACP Go SDK registry and installer package.
type (
	Registry            = sdkreg.Registry
	Agent               = sdkreg.Agent
	PlatformBinary      = sdkreg.PlatformBinary
	PackageDistribution = sdkreg.PackageDistribution
	InstallMethod       = sdkreg.InstallMethod
	InstallStatus       = sdkreg.InstallStatus
	InstallResult       = sdkreg.InstallResult
	Installer           = sdkreg.Installer
	InstallerOption     = sdkreg.InstallerOption
)

const (
	InstallMethodBinary = sdkreg.InstallMethodBinary
	InstallMethodNPX    = sdkreg.InstallMethodNPX
	InstallMethodUVX    = sdkreg.InstallMethodUVX
	InstallMethodManual = sdkreg.InstallMethodManual
)

var (
	ErrAgentNotFound        = sdkreg.ErrAgentNotFound
	ErrPlatformNotSupported = sdkreg.ErrPlatformNotSupported
	ErrUnsupportedArchive   = sdkreg.ErrUnsupportedArchive
	ErrBinaryNotFound       = sdkreg.ErrBinaryNotFound

	CurrentPlatformKey      = sdkreg.CurrentPlatformKey
	PlatformKeyFor          = sdkreg.PlatformKeyFor
	DefaultTargetDir        = sdkreg.DefaultTargetDir
	NewInstaller            = sdkreg.NewInstaller
	WithTargetDir           = sdkreg.WithTargetDir
	WithRegistryClient      = sdkreg.WithRegistryClient
	WithInstallerHTTPClient = sdkreg.WithInstallerHTTPClient
	WithPlatform            = sdkreg.WithPlatform
	WithLookPath            = sdkreg.WithLookPath
)
