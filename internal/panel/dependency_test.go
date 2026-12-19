package panel

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDependencyFailureRecoveryAndRemoval(test *testing.T) {
	panel := setupPanel(test)
	bin := filepath.Join(panel.app.root, "bin")
	npm := "#!/usr/bin/env bash\nprintf 'npm-operation:%s\\n' \"$*\"\nif [ \"$CABBAGE_FAKE_FAIL\" = \"1\" ]; then exit 7; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "npm"), []byte(npm), 0700); err != nil {
		test.Fatal(err)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	waitJob := func(id int64) Object {
		test.Helper()
		var runID int64
		waitUntil(test, 5*time.Second, func() bool {
			_ = panel.app.store.db.QueryRow("SELECT id FROM runs WHERE kind='dependencies' AND task_id=? ORDER BY id DESC LIMIT 1", id).Scan(&runID)
			return runID > 0
		})
		result := panel.finished(test, runID)
		waitUntil(test, 5*time.Second, func() bool { return panel.app.engine.active() == 0 })
		return result
	}
	created := panel.data(test, "POST", "/api/dependencies", []Object{{"name": "fixture-package", "type": 0}}).([]any)[0].(map[string]any)
	id := integer(created["id"])
	if result := waitJob(id); result["status"] != "success" || !strings.Contains(text(result["content"]), " install ") {
		test.Fatal(result)
	}
	test.Setenv("CABBAGE_FAKE_FAIL", "1")
	panel.data(test, "DELETE", "/api/dependencies", []int64{id})
	if result := waitJob(id); result["status"] != "failed" {
		test.Fatal(result)
	}
	test.Setenv("CABBAGE_FAKE_FAIL", "0")
	panel.data(test, "PUT", "/api/dependencies/reinstall", []int64{id})
	if result := waitJob(id); result["status"] != "success" || !strings.Contains(text(result["content"]), " install ") {
		test.Fatal("reinstall did not recover from failed uninstall", result)
	}
	panel.data(test, "DELETE", "/api/dependencies", []int64{id})
	if result := waitJob(id); result["status"] != "success" {
		test.Fatal(result)
	}
	if _, err := panel.app.store.get("dependencies", id); !errors.Is(err, sql.ErrNoRows) {
		test.Fatal("uninstalled record remains", err)
	}
}

func TestAutoInstallDepsFromScriptRunAndDebug(test *testing.T) {
	panel := setupPanel(test)
	panel.data(test, "PUT", "/api/system/settings", Object{"autoInstallDeps": "true"})
	waitDependency := func(name string) int64 {
		test.Helper()
		var id int64
		waitUntil(test, 5*time.Second, func() bool {
			items, _ := panel.app.store.list("dependencies")
			for _, item := range items {
				if text(item["name"]) == name {
					id = integer(item["id"])
					return true
				}
			}
			return false
		})
		return id
	}
	stopDependency := func(id int64) {
		test.Helper()
		panel.app.engine.stop("dependencies", id, 0)
		waitUntil(test, 5*time.Second, func() bool { return panel.app.engine.active() == 0 })
	}
	panel.data(test, "POST", "/api/scripts", Object{"filename": "auto_dep_script.sh", "content": "echo \"ModuleNotFoundError: No module named 'auto-dep-script'\" >&2\nexit 1\n"})
	run := panel.data(test, "PUT", "/api/scripts/run", Object{"filename": "auto_dep_script.sh"}).(map[string]any)
	panel.finished(test, integer(run["runId"]))
	id := waitDependency("auto-dep-script")
	if content := text(panel.data(test, "GET", "/api/logs/run/"+text(integer(run["runId"])), nil).(map[string]any)["content"]); !strings.Contains(content, "已自动添加依赖") {
		test.Fatalf("script run log missing auto-install message: %s", content)
	}
	stopDependency(id)
	debug := panel.data(test, "POST", "/api/scripts/debug", Object{"filename": "auto_dep_debug.sh", "content": "echo \"Error [ERR_MODULE_NOT_FOUND]: Cannot find package 'auto-node-debug' imported from /tmp/x\" >&2\nexit 1\n"}).(map[string]any)
	panel.finished(test, integer(debug["runId"]))
	id = waitDependency("auto-node-debug")
	if content := text(panel.data(test, "GET", "/api/logs/run/"+text(integer(debug["runId"])), nil).(map[string]any)["content"]); !strings.Contains(content, "已自动添加依赖") {
		test.Fatalf("debug run log missing auto-install message: %s", content)
	}
	stopDependency(id)
}

func TestDetectMissingDependenciesReadsLogTail(test *testing.T) {
	panel := setupPanel(test)
	content := strings.Repeat("noise line\n", 60000) + "ModuleNotFoundError: No module named 'tailpkg'\nError [ERR_MODULE_NOT_FOUND]: Cannot find package 'esm-pkg'\n"
	if err := os.WriteFile(filepath.Join(panel.app.root, "logs", "tail.log"), []byte(content), 0600); err != nil {
		test.Fatal(err)
	}
	missing := panel.app.detectMissingDependencies("tail.log")
	names := map[string]bool{}
	for _, item := range missing {
		names[item.Name] = true
	}
	if !names["tailpkg"] || !names["esm-pkg"] {
		test.Fatalf("log tail dependencies not detected: %v", missing)
	}
}
