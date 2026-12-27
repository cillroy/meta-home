package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

func updateEnvFile(path, login, appRepo, alexaRepo, upgraderRepo, version string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("deployment environment file is missing")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("deployment environment file could not be read")
	}
	bom := []byte{}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		bom = data[:3]
		data = data[3:]
	}
	text := string(data)
	newline := "\n"
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(text, newline)
	values := map[string]string{
		"META_HOME_IMAGE_VERSION": version,
		"META_HOME_VERSION":       version,
		"META_HOME_BUILD_ID":      version,
	}
	if login != "" && appRepo != "" && alexaRepo != "" {
		values["META_HOME_IMAGE_REF"] = login + "/" + appRepo + ":" + version
		values["ALEXA_PROXY_IMAGE_REF"] = login + "/" + alexaRepo + ":" + version
	}
	if login != "" && upgraderRepo != "" {
		values["META_HOME_UPGRADER_IMAGE_REF"] = login + "/" + upgraderRepo + ":" + version
	}
	found := map[string]bool{}
	changed := false
	for i, line := range lines {
		key, ok := envKey(line)
		if !ok {
			continue
		}
		next, apply := values[key]
		if !apply {
			continue
		}
		found[key] = true
		if strings.Contains(line, "$") {
			continue
		}
		if key == "META_HOME_IMAGE_REF" || key == "ALEXA_PROXY_IMAGE_REF" || key == "META_HOME_UPGRADER_IMAGE_REF" {
			current := envValue(line)
			prefix := login + "/"
			repo := appRepo + ":"
			if key == "ALEXA_PROXY_IMAGE_REF" {
				repo = alexaRepo + ":"
			}
			if key == "META_HOME_UPGRADER_IMAGE_REF" {
				repo = upgraderRepo + ":"
			}
			if login == "" || repo == ":" || !strings.HasPrefix(current, prefix+repo) {
				continue
			}
		}
		replacement := key + "=" + next
		if line != replacement {
			lines[i] = replacement
			changed = true
		}
	}
	missing := make([]string, 0, 3)
	for _, key := range []string{"META_HOME_IMAGE_VERSION", "META_HOME_VERSION", "META_HOME_BUILD_ID"} {
		if !found[key] {
			missing = append(missing, key+"="+version)
		}
	}
	if len(missing) > 0 {
		changed = true
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = append(lines[:len(lines)-1], append(missing, "")...)
		} else {
			lines = append(lines, missing...)
		}
	}
	if !changed {
		return nil
	}
	backup := fmt.Sprintf("%s.bak-%s", path, time.Now().UTC().Format("20060102-150405"))
	if err := os.WriteFile(backup, append(append([]byte{}, bom...), data...), info.Mode().Perm()); err != nil {
		return fmt.Errorf("could not back up the deployment environment file")
	}
	updated := append(append([]byte{}, bom...), []byte(strings.Join(lines, newline))...)
	if err := os.WriteFile(path, updated, info.Mode().Perm()); err != nil {
		return fmt.Errorf("could not record the installed build")
	}
	return nil
}

var envKeyPattern = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=`)

func envKey(line string) (string, bool) {
	match := envKeyPattern.FindStringSubmatch(line)
	if match == nil {
		return "", false
	}
	return match[1], true
}

func envValue(line string) string {
	if i := strings.Index(line, "="); i >= 0 {
		return strings.TrimSpace(line[i+1:])
	}
	return ""
}
