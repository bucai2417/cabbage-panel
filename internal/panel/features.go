package panel

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- Cron 预览：复用调度器同一解析器，翻译成中文并给出下次执行时间 ----

func describeCron(spec string) string {
	spec = strings.TrimSpace(spec)
	descriptors := map[string]string{
		"@yearly": "每年 1 月 1 日 00:00", "@annually": "每年 1 月 1 日 00:00",
		"@monthly": "每月 1 日 00:00", "@weekly": "每周日 00:00",
		"@daily": "每天 00:00", "@midnight": "每天 00:00", "@hourly": "每小时整点",
	}
	if text, found := descriptors[strings.ToLower(spec)]; found {
		return text
	}
	if strings.HasPrefix(strings.ToLower(spec), "@every ") {
		return "每隔 " + strings.TrimSpace(spec[7:]) + " 执行一次"
	}
	fields := strings.Fields(spec)
	second := ""
	if len(fields) == 6 {
		second, fields = fields[0], fields[1:]
	}
	if len(fields) != 5 {
		return "按 Cron 表达式调度"
	}
	minute, hour, dom, month, dow := fields[0], fields[1], fields[2], fields[3], fields[4]
	weekdays := map[string]string{"0": "周日", "7": "周日", "1": "周一", "2": "周二", "3": "周三", "4": "周四", "5": "周五", "6": "周六",
		"sun": "周日", "mon": "周一", "tue": "周二", "wed": "周三", "thu": "周四", "fri": "周五", "sat": "周六"}
	var when string
	switch {
	case dom == "*" && month == "*" && dow == "*":
		when = "每天"
	case dow != "*" && dom == "*":
		names := []string{}
		for _, part := range strings.Split(dow, ",") {
			if strings.Contains(part, "-") {
				bounds := strings.SplitN(part, "-", 2)
				names = append(names, weekdays[strings.ToLower(bounds[0])]+"至"+weekdays[strings.ToLower(bounds[1])])
			} else if name, found := weekdays[strings.ToLower(part)]; found {
				names = append(names, name)
			} else {
				names = append(names, part)
			}
		}
		when = "每" + strings.Join(names, "、")
	case dom != "*" && month == "*":
		when = "每月 " + dom + " 日"
	case dom != "*" && month != "*":
		when = "每年 " + month + " 月 " + dom + " 日"
	default:
		when = "按计划"
	}
	num := func(value string) (int, bool) {
		n, err := strconv.Atoi(value)
		return n, err == nil
	}
	if h, okH := num(hour); okH {
		if m, okM := num(minute); okM {
			text := fmt.Sprintf("%s %02d:%02d", when, h, m)
			if s, okS := num(second); okS && s != 0 {
				text += fmt.Sprintf(":%02d", s)
			}
			return text
		}
	}
	if strings.HasPrefix(minute, "*/") && hour == "*" {
		return when + "每 " + minute[2:] + " 分钟"
	}
	if strings.HasPrefix(hour, "*/") && minute != "*" {
		if m, ok := num(minute); ok {
			return fmt.Sprintf("%s每 %s 小时的 %02d 分", when, hour[2:], m)
		}
	}
	if hour == "*" && minute != "*" {
		if m, ok := num(minute); ok {
			return fmt.Sprintf("%s每小时的 %02d 分", when, m)
		}
	}
	return when + "（" + spec + "）"
}

func (app *App) cronPreview(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Schedule string `json:"schedule"`
	}
	if err := decode(request, &body); err != nil {
		apiError(writer, err)
		return
	}
	spec := strings.TrimSpace(body.Schedule)
	if spec == "" {
		ok(writer, Object{"valid": true, "description": "仅手动执行", "next": []string{}})
		return
	}
	schedule, err := scheduleParser.Parse(spec)
	if err != nil {
		ok(writer, Object{"valid": false, "description": "表达式无效，保存后不会自动调度", "next": []string{}})
		return
	}
	next := []string{}
	at := time.Now()
	for len(next) < 5 {
		at = schedule.Next(at)
		if at.IsZero() {
			break
		}
		next = append(next, at.Format("2006-01-02 15:04:05"))
	}
	ok(writer, Object{"valid": true, "description": describeCron(spec), "next": next})
}

// ---- 任务失败原因摘要：取最近一次失败日志的最后几行非空内容 ----

func (app *App) lastErrorSummary(kind string, id int64) string {
	var status string
	var logPath *string
	err := app.store.db.QueryRow("SELECT status,log_path FROM runs WHERE kind=? AND task_id=? ORDER BY id DESC LIMIT 1", kind, id).Scan(&status, &logPath)
	if err != nil || (status != "failed" && status != "timeout") || logPath == nil || *logPath == "" {
		return ""
	}
	file, err := os.Open(*logPath)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	const tailSize = 8192
	offset := info.Size() - tailSize
	if offset < 0 {
		offset = 0
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(file, tailSize))
	if err != nil {
		return ""
	}
	lines := []string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		// 跳过面板自己的收尾行，只留脚本输出
		if line == "" || strings.HasPrefix(line, "[大白菜]") || strings.HasPrefix(line, "## ") {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	summary := strings.Join(lines, "\n")
	if len([]rune(summary)) > 300 {
		summary = string([]rune(summary)[:300]) + "…"
	}
	return summary
}

// ---- 订阅同步差异预览：拉取远端到临时目录与本地对比，不落盘 ----

func (app *App) subscriptionPreview(writer http.ResponseWriter, request *http.Request, id int64) {
	item, err := app.store.get("subscriptions", id)
	if err != nil {
		apiError(writer, err)
		return
	}
	alias := text(item["alias"])
	files := map[string]string{}
	ctx := request.Context()
	if text(item["type"]) == "file" {
		content, err := app.downloadText(ctx, text(item["url"]), 4<<20)
		if err != nil {
			apiError(writer, err)
			return
		}
		parsed, _ := url.Parse(text(item["url"]))
		files[filepath.Base(parsed.Path)] = content
	} else {
		temp, err := os.MkdirTemp(app.root, "sub-preview-")
		if err != nil {
			apiError(writer, err)
			return
		}
		defer os.RemoveAll(temp)
		args := []string{"-c", "protocol.file.allow=never", "clone", "--depth", "1"}
		if branch := text(item["branch"]); branch != "" {
			args = append(args, "--branch", branch)
		}
		args = append(args, "--", text(item["url"]), temp)
		if err := app.process(ctx, app.root, io.Discard, "git", args...); err != nil {
			apiError(writer, err)
			return
		}
		var whitelist, blacklist *regexp.Regexp
		if text(item["whitelist"]) != "" {
			whitelist, _ = regexp.Compile(text(item["whitelist"]))
		}
		if text(item["blacklist"]) != "" {
			blacklist, _ = regexp.Compile(text(item["blacklist"]))
		}
		err = filepath.WalkDir(temp, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil || entry.IsDir() {
				if entry != nil && entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "node_modules") {
					return filepath.SkipDir
				}
				return walkErr
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return nil
			}
			relative, _ := filepath.Rel(temp, path)
			relative = filepath.ToSlash(relative)
			if !contains([]string{".py", ".js", ".mjs", ".cjs", ".sh", ".json", ".txt"}, strings.ToLower(filepath.Ext(path))) {
				return nil
			}
			if whitelist != nil && !whitelist.MatchString(relative) {
				return nil
			}
			if blacklist != nil && blacklist.MatchString(relative) {
				return nil
			}
			content, err := readText(path, 4<<20)
			if err != nil {
				return err
			}
			files[relative] = content
			return nil
		})
		if err != nil {
			apiError(writer, err)
			return
		}
	}
	previousFiles := map[string]bool{}
	if previous, valid := item["files"].([]any); valid {
		for _, value := range previous {
			previousFiles[text(value)] = true
		}
	}
	tasks, _ := app.store.list("crons")
	byCommand := map[string]bool{}
	for _, task := range tasks {
		byCommand[text(task["command"])] = true
	}
	added, updated, unchanged, removed, newTasks := []string{}, []string{}, []string{}, []string{}, []string{}
	current := map[string]bool{}
	for relative, content := range files {
		targetName := alias + "/" + relative
		current[targetName] = true
		target, err := safePath(filepath.Join(app.root, "scripts"), targetName)
		if err != nil {
			continue
		}
		switch previous, readErr := readText(target, 4<<20); {
		case readErr != nil:
			added = append(added, targetName)
		case previous != content:
			updated = append(updated, targetName)
		default:
			unchanged = append(unchanged, targetName)
		}
		if boolean(item["autoAddCron"]) && !previousFiles[targetName] && !byCommand["task "+shellQuote(targetName)] {
			if spec := scriptHeaderCron(content); spec != "" {
				name := scriptHeaderEnvName(content)
				if name == "" {
					name = filepath.Base(relative)
				}
				newTasks = append(newTasks, fmt.Sprintf("%s（%s）", name, spec))
			}
		}
	}
	if boolean(item["autoDelCron"]) {
		for name := range previousFiles {
			if !current[name] {
				removed = append(removed, name)
			}
		}
	}
	for _, list := range [][]string{added, updated, unchanged, removed, newTasks} {
		sort.Strings(list)
	}
	ok(writer, Object{"added": added, "updated": updated, "unchanged": unchanged, "removed": removed, "newTasks": newTasks})
}

// ---- 存储占用看板：data 各部分大小 + 最大日志文件 ----
func dirSize(path string) (int64, int) {
	var total int64
	count := 0
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
			count++
		}
		return nil
	})
	return total, count
}

func (app *App) storageStats(writer http.ResponseWriter, request *http.Request) {
	sections := []Object{}
	var grand int64
	for _, name := range []string{"scripts", "logs", "backups", "packages", "config"} {
		size, count := dirSize(filepath.Join(app.root, name))
		grand += size
		sections = append(sections, Object{"name": name, "size": size, "files": count})
	}
	if info, err := os.Stat(filepath.Join(app.root, "cabbage.db")); err == nil {
		grand += info.Size()
		sections = append(sections, Object{"name": "数据库", "size": info.Size(), "files": 1})
	}
	type logFile struct {
		path string
		size int64
	}
	logs := []logFile{}
	_ = filepath.Walk(filepath.Join(app.root, "logs"), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			rel, _ := filepath.Rel(app.root, path)
			logs = append(logs, logFile{rel, info.Size()})
		}
		return nil
	})
	sort.Slice(logs, func(i, j int) bool { return logs[i].size > logs[j].size })
	top := []Object{}
	for i, item := range logs {
		if i >= 8 {
			break
		}
		top = append(top, Object{"path": item.path, "size": item.size})
	}
	ok(writer, Object{"total": grand, "sections": sections, "topLogs": top})
}

// ---- 并发时间线：最近 24 小时任务执行区间 ----
func (app *App) runTimeline(writer http.ResponseWriter, request *http.Request) {
	since := time.Now().Add(-24 * time.Hour).UTC().Format("2006-01-02T15:04:05")
	rows, err := app.store.db.Query("SELECT name,status,started,finished,duration FROM runs WHERE kind='crons' AND started>=? ORDER BY started DESC LIMIT 500", since)
	if err != nil {
		apiError(writer, err)
		return
	}
	defer rows.Close()
	items := []Object{}
	for rows.Next() {
		var name, status, started string
		var finished *string
		var duration float64
		if rows.Scan(&name, &status, &started, &finished, &duration) == nil {
			item := Object{"name": name, "status": status, "started": started, "duration": duration}
			if finished != nil {
				item["finished"] = *finished
			}
			items = append(items, item)
		}
	}
	// 查询取最新 500 条（DESC），返回前翻回时间正序供前端绘图
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	ok(writer, Object{"since": since, "items": items})
}
