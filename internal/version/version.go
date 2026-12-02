package version

import (
	"bufio"
	"regexp"
	"strings"

	upscout "github.com/xushier/upscout"
)

// Section 是 CHANGELOG 中的一个分类。
type Section struct {
	Type  string   `json:"type"`
	Items []string `json:"items"`
}

// Release 是一个版本条目。
type Release struct {
	Version  string    `json:"version"`
	Date     string    `json:"date"`
	Sections []Section `json:"sections"`
}

// Info 是 /api/v1/meta 返回的版本信息。
type Info struct {
	Name       string    `json:"name"`
	Version    string    `json:"version"`
	Commit     string    `json:"commit"`
	BuildDate  string    `json:"build_date"`
	Author     string    `json:"author"`
	Repository string    `json:"repository"`
	Changelog  []Release `json:"changelog"`
}

const (
	AppName    = "UPScout"
	Author     = "小迪"
	Repository = "https://github.com/xushier/upscout"
)

var headerRe = regexp.MustCompile(`^##\s+\[?([^\]]+?)\]?\s*(?:-\s*(\d{4}-\d{2}-\d{2}))?\s*$`)

// Get 组装版本信息。
func Get(ver, commit, buildDate string) Info {
	if ver == "" {
		ver = "dev"
	}
	if commit == "" {
		commit = "unknown"
	}
	return Info{
		Name:       AppName,
		Version:    ver,
		Commit:     shortCommit(commit),
		BuildDate:  buildDate,
		Author:     Author,
		Repository: Repository,
		Changelog:  ParseChangelog(),
	}
}

func shortCommit(c string) string {
	if len(c) > 7 && c != "unknown" {
		return c[:7]
	}
	return c
}

// ParseChangelog 解析内嵌的 Keep a Changelog 文件。
func ParseChangelog() []Release {
	data, err := upscout.ChangelogFS.ReadFile("CHANGELOG.md")
	if err != nil {
		return nil
	}
	return parse(string(data))
}

func parse(content string) []Release {
	var releases []Release
	var current *Release
	var section *Section
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "## ") {
			m := headerRe.FindStringSubmatch(line)
			if m == nil || strings.EqualFold(m[1], "unreleased") {
				current = nil
				section = nil
				continue
			}
			releases = append(releases, Release{Version: m[1], Date: m[2]})
			current = &releases[len(releases)-1]
			section = nil
			continue
		}
		if current == nil {
			continue
		}
		if strings.HasPrefix(line, "### ") {
			current.Sections = append(current.Sections, Section{Type: strings.TrimSpace(strings.TrimPrefix(line, "### "))})
			section = &current.Sections[len(current.Sections)-1]
			continue
		}
		if section != nil && strings.HasPrefix(line, "- ") {
			item := strings.TrimSpace(strings.TrimPrefix(line, "- "))
			if item != "" {
				section.Items = append(section.Items, item)
			}
		}
	}
	return releases
}
