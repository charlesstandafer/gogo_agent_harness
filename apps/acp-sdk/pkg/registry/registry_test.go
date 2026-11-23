package registry_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/registry"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newMockHTTPClient(fn roundTripFunc) *http.Client {
	return &http.Client{Transport: fn}
}

func createZipArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zw.Create(%q) error = %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("w.Write(%q) error = %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zw.Close() error = %v", err)
	}
	return buf.Bytes()
}

func createTarGzArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o755,
			Size: int64(len(content)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tw.WriteHeader(%q) error = %v", name, err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("tw.Write(%q) error = %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tw.Close() error = %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzw.Close() error = %v", err)
	}
	return buf.Bytes()
}

func TestClient_FetchAndCache(t *testing.T) {
	mockJSON := `{
		"version": "1.0.0",
		"agents": [
			{
				"id": "mock-agent",
				"name": "Mock Agent",
				"version": "0.1.0",
				"description": "A test agent",
				"authors": ["Tester"],
				"license": "MIT",
				"distribution": {
					"npx": {
						"package": "@mock/agent@0.1.0",
						"args": ["--acp"]
					}
				}
			}
		]
	}`

	calls := 0
	hc := newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader([]byte(mockJSON))),
		}, nil
	})

	cacheDir := t.TempDir()
	client := registry.NewClient(
		registry.WithURL("https://example.test/registry.json"),
		registry.WithHTTPClient(hc),
		registry.WithCacheDir(cacheDir),
		registry.WithCacheTTL(5*time.Minute),
	)

	ctx := context.Background()
	reg, err := client.Fetch(ctx)
	if err != nil {
		t.Fatalf("client.Fetch() error = %v, want nil", err)
	}
	if len(reg.Agents) != 1 || reg.Agents[0].ID != "mock-agent" {
		t.Fatalf("client.Fetch() agents = %+v, want 1 agent 'mock-agent'", reg.Agents)
	}
	if calls != 1 {
		t.Errorf("server calls = %d, want 1", calls)
	}

	// Second fetch should hit cache without calling transport
	reg2, err := client.Fetch(ctx)
	if err != nil {
		t.Fatalf("client.Fetch() cached error = %v, want nil", err)
	}
	if len(reg2.Agents) != 1 || calls != 1 {
		t.Errorf("cached fetch calls = %d, want 1", calls)
	}
}

func TestInstaller_CheckAgent(t *testing.T) {
	targetDir := t.TempDir()

	// Create a fake installed binary in targetDir
	installedBin := filepath.Join(targetDir, "alpha-agent.exe")
	if err := os.WriteFile(installedBin, []byte("fake-binary"), 0o755); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	// Fake LookPath that resolves "path-agent.exe" and "npx" on system PATH
	fakeLookPath := func(file string) (string, error) {
		switch file {
		case "path-agent", "path-agent.exe":
			return `/usr/local/bin/path-agent`, nil
		case "npx", "npx.exe", "npx.cmd":
			return `/usr/local/bin/npx`, nil
		default:
			return "", errors.New("not found")
		}
	}

	installer := registry.NewInstaller(
		registry.WithTargetDir(targetDir),
		registry.WithPlatform("windows-x86_64"),
		registry.WithLookPath(fakeLookPath),
	)

	// Case 1: Agent binary installed in targetDir
	alphaAgent := registry.Agent{
		ID:      "alpha",
		Name:    "Alpha",
		Version: "1.0.0",
		Distribution: map[string]any{
			"binary": map[string]any{
				"windows-x86_64": map[string]any{
					"archive": "https://example.com/alpha.zip",
					"cmd":     "./alpha-agent.exe",
				},
			},
		},
	}
	stAlpha := installer.CheckAgent(alphaAgent)
	if !stAlpha.Installed {
		t.Errorf("CheckAgent(alpha).Installed = false, want true")
	}
	if stAlpha.InstalledPath != installedBin {
		t.Errorf("CheckAgent(alpha).InstalledPath = %q, want %q", stAlpha.InstalledPath, installedBin)
	}

	// Case 2: Binary agent not installed yet, but installable
	betaAgent := registry.Agent{
		ID:      "beta",
		Name:    "Beta",
		Version: "1.0.0",
		Distribution: map[string]any{
			"binary": map[string]any{
				"windows-x86_64": map[string]any{
					"archive": "https://example.com/beta.zip",
					"cmd":     "./beta-agent.exe",
				},
			},
		},
	}
	stBeta := installer.CheckAgent(betaAgent)
	if stBeta.Installed {
		t.Errorf("CheckAgent(beta).Installed = true, want false")
	}
	if !stBeta.Installable {
		t.Errorf("CheckAgent(beta).Installable = false, want true")
	}

	// Case 3: Agent with declared binary cmd found on system PATH
	pathAgent := registry.Agent{
		ID:      "path-agent",
		Name:    "Path Agent",
		Version: "1.0.0",
		Distribution: map[string]any{
			"binary": map[string]any{
				"windows-x86_64": map[string]any{
					"archive": "https://example.com/path-agent.zip",
					"cmd":     "./path-agent.exe",
				},
			},
		},
	}
	stPath := installer.CheckAgent(pathAgent)
	if !stPath.Installed {
		t.Errorf("CheckAgent(path-agent).Installed = false, want true (found on PATH)")
	}
	if stPath.InstalledPath != `/usr/local/bin/path-agent` {
		t.Errorf("CheckAgent(path-agent).InstalledPath = %q, want /usr/local/bin/path-agent", stPath.InstalledPath)
	}

	// Case 4: NPX-only agent not installed as binary
	npxAgent := registry.Agent{
		ID:      "npx-only-agent",
		Name:    "NPX Agent",
		Version: "1.0.0",
		Distribution: map[string]any{
			"npx": map[string]any{
				"package": "@org/npx-agent",
				"args":    []any{"--acp"},
			},
		},
	}
	stNPX := installer.CheckAgent(npxAgent)
	if stNPX.Installed {
		t.Errorf("CheckAgent(npx-only-agent).Installed = true, want false")
	}
	if stNPX.Method != registry.InstallMethodNPX {
		t.Errorf("CheckAgent(npx-only-agent).Method = %q, want %q", stNPX.Method, registry.InstallMethodNPX)
	}
}

func TestInstaller_InstallZipAndTarGz(t *testing.T) {
	zipBytes := createZipArchive(t, map[string]string{
		"nested/my-zip-agent.exe": "zip-binary-payload",
	})
	tarGzBytes := createTarGzArchive(t, map[string]string{
		"nested/my-tar-agent": "tar-binary-payload",
	})

	hc := newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/agent.zip":
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/zip"}},
				Body:       io.NopCloser(bytes.NewReader(zipBytes)),
			}, nil
		case "/agent.tar.gz":
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/gzip"}},
				Body:       io.NopCloser(bytes.NewReader(tarGzBytes)),
			}, nil
		default:
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(bytes.NewReader(nil)),
			}, nil
		}
	})

	targetDir := t.TempDir()

	// 1. Test ZIP install on windows-x86_64
	winInstaller := registry.NewInstaller(
		registry.WithTargetDir(targetDir),
		registry.WithPlatform("windows-x86_64"),
		registry.WithInstallerHTTPClient(hc),
		registry.WithLookPath(func(string) (string, error) { return "", errors.New("not on path") }),
	)

	zipAgent := registry.Agent{
		ID:      "zip-agent",
		Name:    "Zip Agent",
		Version: "1.2.3",
		Distribution: map[string]any{
			"binary": map[string]any{
				"windows-x86_64": map[string]any{
					"archive": "https://example.test/agent.zip",
					"cmd":     "./my-zip-agent.exe",
					"args":    []any{"--stdio"},
				},
			},
		},
	}

	res, err := winInstaller.Install(context.Background(), zipAgent)
	if err != nil {
		t.Fatalf("winInstaller.Install(zipAgent) error = %v, want nil", err)
	}
	if !res.Status.Installed {
		t.Errorf("InstallResult.Status.Installed = false, want true")
	}
	wantZipPath := filepath.Join(targetDir, "my-zip-agent.exe")
	if res.InstalledPath != wantZipPath {
		t.Errorf("InstallResult.InstalledPath = %q, want %q", res.InstalledPath, wantZipPath)
	}

	// Verify CheckAgent now reports Installed = true
	postCheck := winInstaller.CheckAgent(zipAgent)
	if !postCheck.Installed {
		t.Errorf("CheckAgent(zipAgent) after Install = false, want true")
	}

	// 2. Test TAR.GZ install on linux-x86_64
	linuxInstaller := registry.NewInstaller(
		registry.WithTargetDir(targetDir),
		registry.WithPlatform("linux-x86_64"),
		registry.WithInstallerHTTPClient(hc),
		registry.WithLookPath(func(string) (string, error) { return "", errors.New("not on path") }),
	)

	tarAgent := registry.Agent{
		ID:      "tar-agent",
		Name:    "Tar Agent",
		Version: "2.0.0",
		Distribution: map[string]any{
			"binary": map[string]any{
				"linux-x86_64": map[string]any{
					"archive": "https://example.test/agent.tar.gz",
					"cmd":     "./my-tar-agent",
				},
			},
		},
	}

	resTar, err := linuxInstaller.Install(context.Background(), tarAgent)
	if err != nil {
		t.Fatalf("linuxInstaller.Install(tarAgent) error = %v, want nil", err)
	}
	wantTarPath := filepath.Join(targetDir, "my-tar-agent")
	if resTar.InstalledPath != wantTarPath {
		t.Errorf("InstallResult.InstalledPath = %q, want %q", resTar.InstalledPath, wantTarPath)
	}
}
