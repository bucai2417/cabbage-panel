package panel

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBrowserAssetIntegrity(t *testing.T) {
	asset := browserAssetFor()
	if asset == nil {
		t.Skip("当前平台没有内置浏览器资产")
	}
	for _, candidate := range browserAssets {
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(candidate.SHA256) || candidate.Size <= 0 {
			t.Fatalf("浏览器资产指纹不完整: %+v", candidate)
		}
	}
}

func TestBrowserEnvironmentAndReservedKeys(t *testing.T) {
	panel := setupPanel(t)
	panel.app.helperMu.Lock()
	panel.app.helperAddress = "http://127.0.0.1:5700/api/notifications/send"
	panel.app.helperMu.Unlock()
	panel.data(t, "PUT", "/api/system/settings", Object{
		"browserEnabled": "true", "browserPort": "16022", "browserPath": "",
	})
	panel.data(t, "POST", "/api/envs", []Object{
		{"name": "RY_BROWSER", "value": "http://evil.example"},
		{"name": "CABBAGE_BROWSER_CDP_URL", "value": "http://evil.example"},
	})
	values := map[string]string{}
	for _, entry := range panel.app.environment() {
		pair := strings.SplitN(entry, "=", 2)
		if len(pair) == 2 {
			values[pair[0]] = pair[1]
		}
	}
	if values["RY_BROWSER"] != "http://127.0.0.1:16022" {
		t.Fatalf("RY_BROWSER was overridden: %q", values["RY_BROWSER"])
	}
	if values["CABBAGE_BROWSER_CDP_URL"] != "http://127.0.0.1:16022" {
		t.Fatalf("CABBAGE_BROWSER_CDP_URL was overridden: %q", values["CABBAGE_BROWSER_CDP_URL"])
	}
	if values["CABBAGE_BROWSER_PROFILE"] != panel.app.browserProfileDir() {
		t.Fatalf("CABBAGE_BROWSER_PROFILE mismatch: %q", values["CABBAGE_BROWSER_PROFILE"])
	}
	if !strings.HasPrefix(values["CABBAGE_BROWSER_WS_URL"], "http://") || !strings.HasSuffix(values["CABBAGE_BROWSER_WS_URL"], "/json/version") {
		t.Fatalf("CABBAGE_BROWSER_WS_URL mismatch: %q", values["CABBAGE_BROWSER_WS_URL"])
	}
}

func TestBrowserSettingsValidation(t *testing.T) {
	panel := setupPanel(t)
	for _, body := range []Object{
		{"browserEnabled": "yes"},
		{"browserNoSandbox": "1"},
		{"browserPort": "70000"},
		{"browserIdleMinutes": "-1"},
		{"browserCDPURL": "ftp://127.0.0.1"},
		{"browserPath": "/definitely/not/a/real/browser"},
	} {
		status, _ := panel.call(t, "PUT", "/api/system/settings", body, panel.token)
		if status != 400 {
			t.Fatalf("expected 400 for %v, got %d", body, status)
		}
	}
	status, _ := panel.call(t, "PUT", "/api/system/settings", Object{
		"browserEnabled": "true", "browserPort": "16022", "browserIdleMinutes": "0", "browserCDPURL": "http://127.0.0.1:9222",
	}, panel.token)
	if status != 200 {
		t.Fatalf("valid browser settings rejected: %d", status)
	}
	state := panel.data(t, "GET", "/api/system/browser", nil).(map[string]any)
	if text(state["cdpUrl"]) != "http://127.0.0.1:9222" {
		t.Fatalf("external CDP URL mismatch: %v", state)
	}
}

func TestInstallBrowserPortable(t *testing.T) {
	panel := setupPanel(t)
	asset := browserAssetFor()
	if asset == nil {
		t.Skip("当前平台没有内置浏览器资产")
	}
	binary := "chrome-headless-shell"
	if asset.GOOS == "windows" {
		binary += ".exe"
	}
	archive := buildBrowserZip(t, asset, binary, nil)
	digest := sha256.Sum256(archive)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Length", fmt.Sprint(len(archive)))
		_, _ = writer.Write(archive)
	}))
	defer server.Close()
	panel.data(t, "PUT", "/api/system/settings", Object{"runtimeBrowserMirror": server.URL})
	original := *asset
	asset.SHA256 = hex.EncodeToString(digest[:])
	asset.Size = int64(len(archive))
	asset.DefaultBase = server.URL
	if err := panel.app.installPortableRuntime(context.Background(), asset); err != nil {
		t.Fatal(err)
	}
	if got := panel.app.browserBinary(); got != filepath.Join(panel.app.browserDir(), filepath.FromSlash(binary)) {
		t.Fatalf("browser binary not installed: %q", got)
	}
	asset.SHA256 = strings.Repeat("0", 64)
	if err := panel.app.installPortableRuntime(context.Background(), asset); err == nil {
		t.Fatal("bad digest should fail")
	}
	symlinkArchive := buildBrowserZip(t, asset, binary, func(writer *zip.Writer) error {
		header := &zip.FileHeader{Name: "chrome-headless-shell-link"}
		header.SetMode(os.ModeSymlink | 0777)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = entry.Write([]byte(binary))
		return err
	})
	symlinkDigest := sha256.Sum256(symlinkArchive)
	asset.SHA256 = hex.EncodeToString(symlinkDigest[:])
	asset.Size = int64(len(symlinkArchive))
	if err := panel.app.installPortableRuntime(context.Background(), asset); err == nil {
		t.Fatal("symlink archive should fail")
	}
	*asset = original
}

func TestBrowserStartupArgsAndSamePortProxy(t *testing.T) {
	panel := setupPanel(t)
	cdp := httptest.NewServer(http.NotFoundHandler())
	defer cdp.Close()
	parsed, _ := url.Parse(cdp.URL)
	cdp.Config.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/json/version" {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(fmt.Sprintf(`{"Browser":"HeadlessChrome/test","webSocketDebuggerUrl":"ws://127.0.0.1:%s/devtools/browser/abc"}`, parsed.Port())))
			return
		}
		http.NotFound(writer, request)
	})
	fakeBinary := filepath.Join(panel.app.root, "browser.sh")
	if runtime.GOOS == "windows" {
		fakeBinary = filepath.Join(panel.app.root, "browser.cmd")
		content := fmt.Sprintf("@echo off\r\necho %q %q %q %q %q %q %q %q > %q\r\nexit /b 0\r\n",
			"--remote-debugging-port="+parsed.Port(),
			"--remote-debugging-address=127.0.0.1",
			"--remote-allow-origins=http://127.0.0.1:5700,http://localhost:5700",
			"--user-data-dir="+filepath.ToSlash(panel.app.browserProfileDir()),
			"--no-first-run", "--no-default-browser-check", "--disable-dev-shm-usage", "about:blank",
			filepath.ToSlash(filepath.Join(panel.app.root, "args.txt")))
		if err := os.WriteFile(fakeBinary, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	} else {
		script := fmt.Sprintf("#!/usr/bin/env bash\nprintf '%%s\\n' \"$@\" > %q\ntrap 'exit 0' TERM INT\nwhile :; do sleep 0.2; done\n", filepath.Join(panel.app.root, "args.txt"))
		if err := os.WriteFile(fakeBinary, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	panel.data(t, "PUT", "/api/system/settings", Object{
		"browserEnabled": "true", "browserPort": parsed.Port(), "browserPath": fakeBinary, "browserIdleMinutes": "0",
	})
	if err := panel.app.browserEnsure(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer panel.app.browserStop()
	waitUntil(t, 5*time.Second, func() bool { return fileExists(filepath.Join(panel.app.root, "args.txt")) })
	content, err := os.ReadFile(filepath.Join(panel.app.root, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	received := strings.Split(strings.TrimSpace(string(content)), "\n")
	joined := strings.Join(received, " ")
	if !strings.Contains(joined, "--remote-debugging-address=127.0.0.1") || strings.Contains(joined, "--no-sandbox") || strings.Contains(joined, "--remote-allow-origins=*") {
		t.Fatalf("unsafe browser args: %v", received)
	}
	if !strings.Contains(joined, "--user-data-dir="+filepath.ToSlash(panel.app.browserProfileDir())) {
		t.Fatalf("profile arg missing: %v", received)
	}
	panel.app.browser.mu.Lock()
	token := panel.app.browser.token
	panel.app.browser.mu.Unlock()
	request := httptest.NewRequest("GET", "/cdp/"+token+"/json/version", nil)
	request.Host = "127.0.0.1:5700"
	recorder := httptest.NewRecorder()
	panel.handler.ServeHTTP(recorder, request)
	if recorder.Code != 200 {
		t.Fatalf("CDP proxy status %d: %s", recorder.Code, recorder.Body.String())
	}
	var body Object
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text(body["webSocketDebuggerUrl"]), "ws://127.0.0.1:5700/cdp/"+token+"/devtools/browser/abc") {
		t.Fatalf("ws URL not rewritten: %v", body)
	}
	bad := httptest.NewRequest("GET", "/cdp/"+strings.Repeat("a", 64)+"/json/version", nil)
	badRecorder := httptest.NewRecorder()
	panel.handler.ServeHTTP(badRecorder, bad)
	if badRecorder.Code != 404 {
		t.Fatalf("bad token should 404, got %d", badRecorder.Code)
	}
	panel.app.browserStop()
	panel.app.browser.mu.Lock()
	running := panel.app.browser.cmd != nil
	panel.app.browser.mu.Unlock()
	if running {
		t.Fatal("browser still running after stop")
	}
}

func buildBrowserZip(t *testing.T, asset *runtimeAsset, binary string, extra func(*zip.Writer) error) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	dir := "chrome-headless-shell-" + strings.TrimSuffix(asset.File, ".zip")
	entry, err := writer.Create(dir + "/" + binary)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("#!/usr/bin/env bash\n")); err != nil {
		t.Fatal(err)
	}
	if extra != nil {
		if err := extra(writer); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
