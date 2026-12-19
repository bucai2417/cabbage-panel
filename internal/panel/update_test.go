package panel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (transport fixtureTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestSignedUpdateRejectsTampering(test *testing.T) {
	panel := setupPanel(test)
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		test.Fatal(err)
	}
	panel.app.updateKey = base64.StdEncoding.EncodeToString(public)
	if err := panel.app.store.setSetting("githubRepo", "example/cabbage"); err != nil {
		test.Fatal(err)
	}
	binary := []byte("fixture executable bytes, never executed")
	digest := sha256.Sum256(binary)
	manifest, err := json.Marshal(UpdateManifest{Version: "1.1.0", Assets: []UpdateAsset{{OS: runtime.GOOS, Arch: runtime.GOARCH, Name: "cabbage-fixture", SHA256: hex.EncodeToString(digest[:])}}})
	if err != nil {
		test.Fatal(err)
	}
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(private, manifest))
	release := Release{Tag: "v1.1.0", Assets: []ReleaseAsset{{Name: "manifest.json", URL: "https://github.com/example/cabbage/manifest.json"}, {Name: "manifest.sig", URL: "https://github.com/example/cabbage/manifest.sig"}, {Name: "cabbage-fixture", URL: "https://github.com/example/cabbage/cabbage-fixture"}}}
	releaseBytes, _ := json.Marshal(release)
	responses := map[string][]byte{"/repos/example/cabbage/releases/latest": releaseBytes, "/example/cabbage/manifest.json": manifest, "/example/cabbage/manifest.sig": []byte(signature), "/example/cabbage/cabbage-fixture": binary}
	panel.app.client.Transport = fixtureTransport(func(request *http.Request) (*http.Response, error) {
		data, found := responses[request.URL.Path]
		status := 200
		if !found {
			status = 404
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), Request: request}, nil
	})
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err != nil {
		test.Fatal(err)
	}
	staged, err := os.ReadFile(filepath.Join(panel.app.root, "updates", "cabbage.next"))
	if err != nil || !bytes.Equal(staged, binary) {
		test.Fatal("staged bytes mismatch", err)
	}
	responses["/example/cabbage/cabbage-fixture"] = []byte("tampered")
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		test.Fatal("tampered executable accepted", err)
	}
	responses["/example/cabbage/manifest.json"] = append(manifest, ' ')
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err == nil || !strings.Contains(err.Error(), "签名") {
		test.Fatal("tampered manifest accepted", err)
	}
}

func TestUnsignedUpdateRequiresExplicitOptIn(test *testing.T) {
	panel := setupPanel(test)
	// 未嵌入公钥：默认拒绝更新，必须显式开启 allowUnsignedUpdates。
	panel.app.updateKey = ""
	if err := panel.app.store.setSetting("githubRepo", "example/cabbage"); err != nil {
		test.Fatal(err)
	}
	binary := []byte("unsigned fixture executable bytes, never executed")
	digest := sha256.Sum256(binary)
	manifest, err := json.Marshal(UpdateManifest{Version: "1.1.0", Assets: []UpdateAsset{{OS: runtime.GOOS, Arch: runtime.GOARCH, Name: "cabbage-fixture", SHA256: hex.EncodeToString(digest[:])}}})
	if err != nil {
		test.Fatal(err)
	}
	release := Release{Tag: "v1.1.0", Assets: []ReleaseAsset{
		{Name: "manifest.json", URL: "https://github.com/example/cabbage/manifest.json"},
		{Name: "cabbage-fixture", URL: "https://github.com/example/cabbage/cabbage-fixture"},
	}}
	releaseBytes, _ := json.Marshal(release)
	responses := map[string][]byte{
		"/repos/example/cabbage/releases/latest": releaseBytes,
		"/example/cabbage/manifest.json":         manifest,
		"/example/cabbage/cabbage-fixture":       binary,
	}
	panel.app.client.Transport = fixtureTransport(func(request *http.Request) (*http.Response, error) {
		data, found := responses[request.URL.Path]
		status := 200
		if !found {
			status = 404
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), Request: request}, nil
	})
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err == nil || !strings.Contains(err.Error(), "未签名") {
		test.Fatalf("unsigned update accepted without opt-in: %v", err)
	}
	if err := panel.app.store.setSetting("allowUnsignedUpdates", "true"); err != nil {
		test.Fatal(err)
	}
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err != nil {
		test.Fatalf("unsigned update rejected after opt-in: %v", err)
	}
	staged, err := os.ReadFile(filepath.Join(panel.app.root, "updates", "cabbage.next"))
	if err != nil || !bytes.Equal(staged, binary) {
		test.Fatal("staged bytes mismatch", err)
	}
	responses["/example/cabbage/cabbage-fixture"] = []byte("tampered")
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		test.Fatal("tampered unsigned executable accepted", err)
	}
}

func TestDataDirectoryExclusiveLock(test *testing.T) {
	panel := setupPanel(test)
	second, err := New(panel.app.root, "1.0.0", "test", "")
	if err == nil {
		second.Close()
		test.Fatal("second process opened the same data directory")
	}
	if !strings.Contains(err.Error(), "占用") {
		test.Fatal(err)
	}
}

func TestBackupBusyReturnsImmediately(test *testing.T) {
	panel := setupPanel(test)
	id := panel.task(test, "active", "sleep 20", nil)
	runID := panel.run(test, id)
	status, _ := panel.call(test, "POST", "/api/backups/export", nil, panel.token)
	if status != 409 {
		test.Fatal("backup did not report busy", status)
	}
	panel.data(test, "PUT", "/api/crons/stop", []int64{id})
	if panel.finished(test, runID)["status"] != "cancelled" {
		test.Fatal("cancel after backup failed")
	}
}

type resetReader struct{}

func (resetReader) Read([]byte) (int, error) { return 0, errors.New("connection reset by peer") }

func TestUpdateUsesGitHubProxy(test *testing.T) {
	panel := setupPanel(test)
	panel.app.updateKey = ""
	if err := panel.app.store.setSetting("githubRepo", "example/cabbage"); err != nil {
		test.Fatal(err)
	}
	if err := panel.app.store.setSetting("allowUnsignedUpdates", "true"); err != nil {
		test.Fatal(err)
	}
	if err := panel.app.store.setSetting("githubProxy", "https://mirror.example/{url}"); err != nil {
		test.Fatal(err)
	}
	binary := []byte("proxy fixture executable bytes")
	digest := sha256.Sum256(binary)
	manifest, err := json.Marshal(UpdateManifest{Version: "1.1.0", Assets: []UpdateAsset{{OS: runtime.GOOS, Arch: runtime.GOARCH, Name: "cabbage-fixture", SHA256: hex.EncodeToString(digest[:])}}})
	if err != nil {
		test.Fatal(err)
	}
	release := Release{Tag: "v1.1.0", Assets: []ReleaseAsset{
		{Name: "manifest.json", URL: "https://github.com/example/cabbage/manifest.json"},
		{Name: "cabbage-fixture", URL: "https://github.com/example/cabbage/cabbage-fixture"},
	}}
	releaseBytes, _ := json.Marshal(release)
	requests := 0
	panel.app.client.Transport = fixtureTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.URL.Host != "mirror.example" {
			test.Fatalf("update request did not use GitHub proxy: %s", request.URL)
		}
		original := strings.TrimPrefix(request.URL.Path, "/")
		var data []byte
		switch {
		case strings.HasSuffix(original, "/releases/latest"):
			data = releaseBytes
		case strings.HasSuffix(original, "/manifest.json"):
			data = manifest
		case strings.HasSuffix(original, "/cabbage-fixture"):
			data = binary
		default:
			return &http.Response{StatusCode: 404, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil)), Request: request}, nil
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), Request: request}, nil
	})
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err != nil {
		test.Fatal(err)
	}
	if requests < 3 {
		test.Fatalf("expected proxied requests, got %d", requests)
	}
	staged, err := os.ReadFile(filepath.Join(panel.app.root, "updates", "cabbage.next"))
	if err != nil || !bytes.Equal(staged, binary) {
		test.Fatal("proxied update staged bytes mismatch", err)
	}
}

func TestUpdateDownloadResumesWithRange(test *testing.T) {
	panel := setupPanel(test)
	panel.app.updateKey = ""
	if err := panel.app.store.setSetting("githubRepo", "example/cabbage"); err != nil {
		test.Fatal(err)
	}
	if err := panel.app.store.setSetting("allowUnsignedUpdates", "true"); err != nil {
		test.Fatal(err)
	}
	binary := bytes.Repeat([]byte("0123456789abcdef"), 256)
	cut := len(binary) / 2
	digest := sha256.Sum256(binary)
	manifest, err := json.Marshal(UpdateManifest{Version: "1.1.0", Assets: []UpdateAsset{{OS: runtime.GOOS, Arch: runtime.GOARCH, Name: "cabbage-fixture", SHA256: hex.EncodeToString(digest[:])}}})
	if err != nil {
		test.Fatal(err)
	}
	release := Release{Tag: "v1.1.0", Assets: []ReleaseAsset{
		{Name: "manifest.json", URL: "https://github.com/example/cabbage/manifest.json"},
		{Name: "cabbage-fixture", URL: "https://github.com/example/cabbage/cabbage-fixture"},
	}}
	releaseBytes, _ := json.Marshal(release)
	ranges := []string{}
	panel.app.client.Transport = fixtureTransport(func(request *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(request.URL.Path, "/releases/latest"):
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(releaseBytes)), Request: request}, nil
		case strings.HasSuffix(request.URL.Path, "/manifest.json"):
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(manifest)), Request: request}, nil
		case strings.HasSuffix(request.URL.Path, "/cabbage-fixture"):
			ranges = append(ranges, request.Header.Get("Range"))
			if request.Header.Get("Range") == fmt.Sprintf("bytes=%d-", cut) {
				return &http.Response{StatusCode: http.StatusPartialContent, Header: make(http.Header), ContentLength: int64(len(binary) - cut), Body: io.NopCloser(bytes.NewReader(binary[cut:])), Request: request}, nil
			}
			return &http.Response{StatusCode: 200, ContentLength: int64(len(binary)), Header: make(http.Header), Body: io.NopCloser(io.MultiReader(bytes.NewReader(binary[:cut]), resetReader{})), Request: request}, nil
		}
		return &http.Response{StatusCode: 404, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(nil)), Request: request}, nil
	})
	if err := panel.app.stageUpdate(context.Background(), io.Discard); err != nil {
		test.Fatal(err)
	}
	if len(ranges) < 2 || ranges[0] != "" || ranges[1] != fmt.Sprintf("bytes=%d-", cut) {
		test.Fatalf("download did not resume with Range: %v", ranges)
	}
	staged, err := os.ReadFile(filepath.Join(panel.app.root, "updates", "cabbage.next"))
	if err != nil || !bytes.Equal(staged, binary) {
		test.Fatal("resumed update staged bytes mismatch", err)
	}
}

func TestGitHubProxySettingValidation(test *testing.T) {
	panel := setupPanel(test)
	for _, value := range []string{"ftp://example.com/", "https://user:pass@example.com/", "not a url"} {
		status, response := panel.call(test, "PUT", "/api/system/settings", Object{"githubProxy": value}, panel.token)
		if status != 400 {
			test.Fatalf("invalid githubProxy accepted: %q %v", value, response)
		}
	}
	for _, value := range []string{"", "https://gh-proxy.com/", "https://gh-proxy.com/{url}"} {
		status, response := panel.call(test, "PUT", "/api/system/settings", Object{"githubProxy": value}, panel.token)
		if status != 200 {
			test.Fatalf("valid githubProxy rejected: %q %v", value, response)
		}
	}
}
