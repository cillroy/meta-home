package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const (
	metaHomeLogDirEnv  = "META_HOME_LOG_DIR"
	metaHomeLogDirPath = "/app/logs"
	metaHomeLogUID     = 65532
)

func ensureHostLogDir() {
	dir := strings.TrimSpace(os.Getenv("META_HOME_UPGRADER_LOG_DIR"))
	if dir == "" {
		dir = "/deploy/logs"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.Chown(dir, metaHomeLogUID, metaHomeLogUID)
}

func ensureMetaHomeLogPersistence(doc *inspectDoc, service string) error {
	if doc == nil || service != serviceHome {
		return nil
	}
	ensureHostLogDir()
	hostDir := deployHostDir(doc)
	if hostDir == "" {
		return nil
	}
	cfg := map[string]any{}
	if len(doc.HostConfig) > 0 && string(doc.HostConfig) != "null" {
		if err := json.Unmarshal(doc.HostConfig, &cfg); err != nil {
			return fmt.Errorf("could not read Meta Home mounts")
		}
	}
	binds := hostBinds(cfg)
	if !hasBindDestination(binds, metaHomeLogDirPath) {
		binds = append(binds, joinHostPath(hostDir, "logs")+":"+metaHomeLogDirPath)
	}
	cfg["Binds"] = binds
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("could not keep the Meta Home logs mount")
	}
	doc.HostConfig = raw
	doc.Config.Env = replaceEnv(doc.Config.Env, map[string]string{metaHomeLogDirEnv: metaHomeLogDirPath})
	return nil
}

func deployHostDir(doc *inspectDoc) string {
	if doc == nil {
		return ""
	}
	if doc.Config.Labels != nil {
		if dir := strings.TrimSpace(doc.Config.Labels["com.docker.compose.project.working_dir"]); dir != "" {
			return dir
		}
	}
	cfg := map[string]any{}
	if len(doc.HostConfig) > 0 && string(doc.HostConfig) != "null" {
		_ = json.Unmarshal(doc.HostConfig, &cfg)
	}
	for _, bind := range hostBinds(cfg) {
		source, dest := splitBind(bind)
		if dest == "/app/config" && source != "" {
			return parentHostPath(source)
		}
	}
	return ""
}

func hostBinds(cfg map[string]any) []string {
	var binds []string
	if raw, ok := cfg["Binds"].([]any); ok {
		for _, item := range raw {
			if bind, ok := item.(string); ok && strings.TrimSpace(bind) != "" {
				binds = append(binds, bind)
			}
		}
	}
	if len(binds) > 0 {
		return binds
	}
	raw, ok := cfg["Mounts"].([]any)
	if !ok {
		return binds
	}
	for _, item := range raw {
		mount, ok := item.(map[string]any)
		if !ok {
			continue
		}
		source, _ := mount["Source"].(string)
		dest, _ := mount["Target"].(string)
		if dest == "" {
			dest, _ = mount["Destination"].(string)
		}
		if source == "" || dest == "" {
			continue
		}
		bind := source + ":" + dest
		if rw, ok := mount["RW"].(bool); ok && !rw {
			bind += ":ro"
		}
		binds = append(binds, bind)
	}
	return binds
}

func hasBindDestination(binds []string, dest string) bool {
	for _, bind := range binds {
		_, got := splitBind(bind)
		if got == dest {
			return true
		}
	}
	return false
}

func splitBind(bind string) (string, string) {
	bind = strings.TrimSpace(bind)
	idx := strings.LastIndex(bind, ":/")
	if idx < 0 {
		return "", ""
	}
	source := bind[:idx]
	rest := bind[idx+1:]
	dest, _, _ := strings.Cut(rest, ":")
	return source, dest
}

func joinHostPath(dir, name string) string {
	dir = strings.TrimRight(strings.TrimSpace(dir), `\/`)
	if strings.Contains(dir, `\`) {
		return dir + `\` + name
	}
	return dir + "/" + name
}

func parentHostPath(path string) string {
	path = strings.TrimRight(strings.TrimSpace(path), `\/`)
	if i := strings.LastIndexAny(path, `\/`); i >= 0 {
		return path[:i]
	}
	return ""
}
