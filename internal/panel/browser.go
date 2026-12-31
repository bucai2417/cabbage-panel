package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// browserAssets 收录经过实测的 Chrome for Testing chrome-headless-shell 资产。
// SHA256 与 Size 取自 npmmirror 镜像实测，默认镜像与 Google 官方字节一致。
var browserAssets = []runtimeAsset{
	{Runtime: "Browser", Version: "159.0.8154.112", GOOS: "windows", GOARCH: "amd64", File: "chrome-headless-shell-win64.zip", DefaultBase: "https://registry.npmmirror.com/-/binary/chrome-for-testing/159.0.8154.112/win64", MirrorKey: "runtimeBrowserMirror", SHA256: "7ad3b156ffc0c19e6cb6ecb2767c00b4d97496425d1792688e1a98bed58e8ccd", Size: 130120919, StripRoot: true},
	{Runtime: "Browser", Version: "159.0.8154.112", GOOS: "windows", GOARCH: "386", File: "chrome-headless-shell-win32.zip", DefaultBase: "https://registry.npmmirror.com/-/binary/chrome-for-testing/159.0.8154.112/win32", MirrorKey: "runtimeBrowserMirror", SHA256: "05114b94562f38218fcf7fc85ff58f88228f123c73680366206074f2b13dad92", Size: 119836995, StripRoot: true},
	{Runtime: "Browser", Version: "159.0.8154.112", GOOS: "linux", GOARCH: "amd64", File: "chrome-headless-shell-linux64.zip", DefaultBase: "https://registry.npmmirror.com/-/binary/chrome-for-testing/159.0.8154.112/linux64", MirrorKey: "runtimeBrowserMirror", SHA256: "698e182d4e1144476a76e1453057a7cd8b4a5532270ff8813942df620b02a802", Size: 131970436, StripRoot: true},
	{Runtime: "Browser", Version: "159.0.8154.112", GOOS: "linux", GOARCH: "arm64", File: "chrome-headless-shell-linux-arm64.zip", DefaultBase: "https://registry.npmmirror.com/-/binary/chrome-for-testing/159.0.8154.112/linux-arm64", MirrorKey: "runtimeBrowserMirror", SHA256: "c9133d3f2ab193c266b6b5611e65d30813c8168896e15d00440df4030757bd00", Size: 130065932, StripRoot: true},
	{Runtime: "Browser", Version: "159.0.8154.112", GOOS: "darwin", GOARCH: "arm64", File: "chrome-headless-shell-mac-arm64.zip", DefaultBase: "https://registry.npmmirror.com/-/binary/chrome-for-testing/159.0.8154.112/mac-arm64", MirrorKey: "runtimeBrowserMirror", SHA256: "8f64b835cbc04ab0a6f6cf014fcf5b1acd97bc386045e96d5e3d8fddc9714a54", Size: 105866992, StripRoot: true},
	{Runtime: "Browser", Version: "159.0.8154.112", GOOS: "darwin", GOARCH: "amd64", File: "chrome-headless-shell-mac-x64.zip", DefaultBase: "https://registry.npmmirror.com/-/binary/chrome-for-testing/159.0.8154.112/mac-x64", MirrorKey: "runtimeBrowserMirror", SHA256: "07deeee4d25bd2e561f7c5c215dd777e0d691f2088956f73d473323a8d3075a8", Size: 112225692, StripRoot: true},
}

var browserTokenPattern = regexp.MustCompile("^[0-9a-f]{64}$")

type browserManager struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	port       int
	token      string
	lastUsed   time.Time
	lastError  string
	idleStop   chan struct{}
	idleCancel context.CancelFunc
}

func (app *App) browserDir() string {
	return filepath.Join(app.root, "packages", "browser")
}

func (app *App) browserProfileDir() string {
	return filepath.Join(app.root, "packages", "browser-profile")
}

func browserAssetFor() *runtimeAsset {
	for index := range browserAssets {
		asset := &browserAssets[index]
		if asset.GOOS == runtime.GOOS && asset.GOARCH == runtime.GOARCH {
			return asset
		}
	}
	return nil
}

func (app *App) browserBinary() string {
	configured := strings.TrimSpace(app.store.setting("browserPath", ""))
	if configured != "" {
		return configured
	}
	base := app.browserDir()
	candidates := []string{"chrome-headless-shell", "chrome-headless-shell.exe"}
	if runtime.GOOS == "darwin" {
		candidates = []string{"chrome-headless-shell-mac-arm64/chrome-headless-shell", "chrome-headless-shell-mac-x64/chrome-headless-shell"}
	}
	for _, candidate := range candidates {
		path := filepath.Join(base, filepath.FromSlash(candidate))
		if fileExists(path) {
			return path
		}
	}
	return ""
}

func (app *App) browserPort() int {
	port, err := strconv.Atoi(strings.TrimSpace(app.store.setting("browserPort", "16002")))
	if err != nil || port < 1 || port > 65535 {
		return 16002
	}
	return port
}

func (app *App) browserEnabled() bool {
	return app.store.setting("browserEnabled", "false") == "true"
}

func (app *App) browserExternalURL() string {
	return strings.TrimRight(strings.TrimSpace(app.store.setting("browserCDPURL", "")), "/")
}

// browserLocalURL 返回脚本可直接使用的 CDP 基址；零改动兼容 RY_BROWSER 默认 127.0.0.1:16002。
func (app *App) browserLocalURL() string {
	if external := app.browserExternalURL(); external != "" {
		return external
	}
	return fmt.Sprintf("http://127.0.0.1:%d", app.browserPort())
}

// samePortCdpBase 返回面板同端口 /cdp/<token> 代理地址（不套用外部 CDP）。
func (app *App) samePortCdpBase() string {
	app.browser.mu.Lock()
	token := app.browser.token
	app.browser.mu.Unlock()
	app.helperMu.RLock()
	helper := app.helperAddress
	app.helperMu.RUnlock()
	if token == "" || helper == "" {
		return ""
	}
	base, err := url.Parse(helper)
	if err != nil {
		return ""
	}
	return "http://" + base.Host + "/cdp/" + token
}

// browserSamePortURL 返回脚本可用的同端口代理地址；外部 CDP 模式直接返回外部地址。
func (app *App) browserSamePortURL() string {
	if external := app.browserExternalURL(); external != "" {
		return external
	}
	return app.samePortCdpBase()
}

func (app *App) browserStatus() Object {
	app.browser.mu.Lock()
	running := app.browser.cmd != nil
	port := app.browser.port
	lastError := app.browser.lastError
	app.browser.mu.Unlock()
	if port == 0 {
		port = app.browserPort()
	}
	binary := app.browserBinary()
	asset := browserAssetFor()
	status := Object{
		"enabled":        app.browserEnabled(),
		"available":      binary != "",
		"running":        running,
		"path":           binary,
		"port":           port,
		"cdpUrl":         app.browserLocalURL(),
		"samePortCdpUrl": app.browserSamePortURL(),
		"profilePath":    app.browserProfileDir(),
		"installable":    asset != nil && asset.SHA256 != "" && asset.Size > 0,
		"version":        "",
		"error":          lastError,
		"external":       app.browserExternalURL() != "",
		"noSandbox":      app.store.setting("browserNoSandbox", "false") == "true",
		"idleMinutes":    app.browserIdleMinutes(),
	}
	if binary != "" {
		if output, err := exec.Command(binary, "--version").Output(); err == nil {
			status["version"] = strings.TrimSpace(string(output))
		}
	}
	return status
}

func (app *App) browserIdleMinutes() int {
	minutes, err := strconv.Atoi(strings.TrimSpace(app.store.setting("browserIdleMinutes", "10")))
	if err != nil || minutes < 0 || minutes > 1440 {
		return 10
	}
	return minutes
}

// browserHealth 用回环专用客户端检查 CDP；不能复用 app.client.Transport（会拦截 127.0.0.1）。
var browserHealthClient = &http.Client{Timeout: 2 * time.Second}

func browserVersion(port int) (Object, error) {
	response, err := browserHealthClient.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	var info Object
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&info); err != nil {
		return nil, err
	}
	return info, nil
}

func (app *App) browserEnsure(ctx context.Context) error {
	if app.browserExternalURL() != "" {
		return nil
	}
	if !app.browserEnabled() {
		return errors.New("内置浏览器未启用，请在设置 → 运行环境开启")
	}
	binary := app.browserBinary()
	if binary == "" {
		return errors.New("尚未安装内置浏览器，请在设置 → 运行环境点击安装")
	}
	port := app.browserPort()
	app.browser.mu.Lock()
	if app.browser.cmd != nil && app.browser.port == port {
		app.browser.lastUsed = time.Now()
		app.browser.mu.Unlock()
		if _, err := browserVersion(port); err == nil {
			return nil
		}
		app.browser.stopLocked()
		app.browser.mu.Unlock()
		return app.browserStart(ctx, binary, port)
	}
	app.browser.mu.Unlock()
	return app.browserStart(ctx, binary, port)
}

func (app *App) browserStart(ctx context.Context, binary string, port int) error {
	app.browser.mu.Lock()
	if app.browser.cmd != nil {
		if app.browser.port == port {
			app.browser.lastUsed = time.Now()
			app.browser.mu.Unlock()
			return nil
		}
		app.browser.stopLocked()
	}
	if port == 0 {
		port = app.browserPort()
	}
	profile := app.browserProfileDir()
	if err := os.MkdirAll(profile, 0700); err != nil {
		app.browser.mu.Unlock()
		return err
	}
	for _, stale := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		_ = os.Remove(filepath.Join(profile, stale))
	}
	app.helperMu.RLock()
	panelAddress := app.helperAddress
	app.helperMu.RUnlock()
	panelPort := "5700"
	if parsed, err := url.Parse(panelAddress); err == nil && parsed.Port() != "" {
		panelPort = parsed.Port()
	}
	args := []string{
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--remote-debugging-address=127.0.0.1",
		"--remote-allow-origins=http://127.0.0.1:" + panelPort + ",http://localhost:" + panelPort,
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-dev-shm-usage",
	}
	if app.store.setting("browserNoSandbox", "false") == "true" {
		args = append(args, "--no-sandbox")
	}
	args = append(args, "about:blank")

	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = app.root
	configureProcess(command)
	command.Cancel = func() error { return terminateProcess(command) }
	if err := command.Start(); err != nil {
		app.browser.lastError = "浏览器启动失败: " + err.Error()
		app.browser.mu.Unlock()
		return errors.New(app.browser.lastError)
	}
	app.browser.cmd = command
	app.browser.port = port
	app.browser.lastUsed = time.Now()
	app.browser.lastError = ""
	app.browser.mu.Unlock()

	ready := false
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := browserVersion(port); err == nil {
			ready = true
			break
		}
		select {
		case <-ctx.Done():
			app.browserStop()
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	if !ready {
		app.browserStop()
		app.browser.mu.Lock()
		app.browser.lastError = "浏览器启动超时，请检查浏览器二进制与系统依赖"
		message := app.browser.lastError
		app.browser.mu.Unlock()
		return errors.New(message)
	}
	app.browserStartIdleWatcher()
	return nil
}

func (app *App) browserStop() {
	app.browser.mu.Lock()
	defer app.browser.mu.Unlock()
	app.browser.stopLocked()
}

func (b *browserManager) stopLocked() {
	if b.idleCancel != nil {
		b.idleCancel()
		b.idleCancel = nil
		b.idleStop = nil
	}
	if b.cmd != nil {
		terminateProcess(b.cmd)
		_ = b.cmd.Wait()
		b.cmd = nil
	}
	b.port = 0
}

func (app *App) browserStartIdleWatcher() {
	minutes := app.browserIdleMinutes()
	if minutes <= 0 {
		return
	}
	stop := make(chan struct{})
	app.browser.mu.Lock()
	if app.browser.idleCancel != nil {
		app.browser.idleCancel()
	}
	_, cancel := context.WithCancel(context.Background())
	app.browser.idleStop = stop
	app.browser.idleCancel = cancel
	app.browser.mu.Unlock()
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if app.engine.active() > 0 {
					continue
				}
				app.browser.mu.Lock()
				idle := !app.browser.lastUsed.IsZero() && time.Since(app.browser.lastUsed) > time.Duration(minutes)*time.Minute
				app.browser.mu.Unlock()
				if idle {
					app.browserStop()
					return
				}
			}
		}
	}()
}

// browserCDPProxy 在面板同一端口上反向代理本机 CDP，并把 ws URL 改写成同端口路径。
func (app *App) browserCDPProxy(writer http.ResponseWriter, request *http.Request, path string) {
	parts := strings.SplitN(path, "/", 2)
	if len(parts) == 0 || !browserTokenPattern.MatchString(parts[0]) {
		http.NotFound(writer, request)
		return
	}
	token := parts[0]
	tail := "/"
	if len(parts) == 2 {
		tail += parts[1]
	}
	app.browser.mu.Lock()
	valid := app.browser.token == token
	port := app.browser.port
	app.browser.mu.Unlock()
	if !valid || port <= 0 {
		http.NotFound(writer, request)
		return
	}
	host := request.Host
	if host == "" {
		host = "127.0.0.1:" + strconv.Itoa(port)
	}
	target, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	if err != nil {
		http.Error(writer, "CDP 代理不可用", 502)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	original := proxy.Director
	proxy.Director = func(out *http.Request) {
		original(out)
		out.URL.Path = tail
		out.URL.RawPath = ""
		out.Host = target.Host
		out.Header.Del("Authorization")
	}
	proxy.ModifyResponse = func(response *http.Response) error {
		data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err != nil {
			return err
		}
		_ = response.Body.Close()
		prefix := fmt.Sprintf("ws://127.0.0.1:%d", port)
		replacement := "ws://" + host + "/cdp/" + token
		data = bytes.ReplaceAll(data, []byte(prefix), []byte(replacement))
		response.Body = io.NopCloser(bytes.NewReader(data))
		response.Header.Del("Content-Encoding")
		response.ContentLength = int64(len(data))
		response.Header.Set("Content-Length", strconv.Itoa(len(data)))
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "内置浏览器不可用: "+err.Error(), 502)
	}
	proxy.ServeHTTP(writer, request)
}

func (app *App) browserControlAPI(writer http.ResponseWriter, request *http.Request, path string) {
	if request.Method != "POST" {
		fail(writer, 405, "方法不支持")
		return
	}
	if path == "/system/browser/stop" {
		app.browserStop()
		ok(writer, app.browserStatus())
		return
	}
	if err := app.browserEnsure(request.Context()); err != nil {
		fail(writer, 400, err.Error())
		return
	}
	ok(writer, app.browserStatus())
}
