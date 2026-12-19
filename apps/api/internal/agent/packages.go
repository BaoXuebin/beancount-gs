package agent

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
	"unicode/utf8"
)

//go:embed official/depreciation/SKILL.md
var Official string

const MaxArchive = 1 << 20
const MaxDocument = 64 << 10

// No extraction or executable content. Support a root SKILL.md or one enclosing directory.
func ReadPackage(data []byte) (Skill, string, error) {
	invalid := errors.New("请上传只包含 SKILL.md 和可选 README.md、LICENSE 的 ZIP，支持一层目录")
	if len(data) > MaxArchive {
		return Skill{}, "", invalid
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 4 {
		return Skill{}, "", invalid
	}
	var doc string
	seen := map[string]bool{}
	prefix := ""
	for _, f := range z.File {
		path := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(path) || strings.ContainsAny(path, "\\:") || strings.Count(path, "/") > 1 || path == "." || f.UncompressedSize64 > MaxDocument {
			return Skill{}, "", invalid
		}
		if f.FileInfo().IsDir() {
			if strings.Contains(path, "/") || prefix != "" && prefix != path {
				return Skill{}, "", invalid
			}
			prefix = path
			continue
		}
		if !f.Mode().IsRegular() {
			return Skill{}, "", invalid
		}
		folder, name, nested := strings.Cut(path, "/")
		if !nested {
			name = folder
			folder = ""
		}
		if (prefix != "" || len(seen) > 0) && folder != prefix {
			return Skill{}, "", invalid
		}
		prefix = folder
		if seen[name] || (name != "SKILL.md" && name != "README.md" && name != "LICENSE") {
			return Skill{}, "", invalid
		}
		seen[name] = true
		reader, err := f.Open()
		if err != nil {
			return Skill{}, "", invalid
		}
		raw, err := io.ReadAll(io.LimitReader(reader, MaxDocument+1))
		reader.Close()
		if err != nil || len(raw) > MaxDocument || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			return Skill{}, "", invalid
		}
		if name == "SKILL.md" {
			doc = strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n")
		}
	}
	if doc == "" {
		return Skill{}, "", invalid
	}
	s, err := parse(doc)
	if err != nil {
		return Skill{}, "", fmt.Errorf("SKILL.md 格式错误：%w", err)
	}
	if len(s.Description) > 512 || len(s.Version) > 48 || strings.ContainsAny(s.Description+s.Version, "\r\n") {
		return Skill{}, "", invalid
	}
	return s, doc, nil
}

func OfficialZip() ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("depreciation/SKILL.md")
	if err != nil {
		return nil, err
	}
	if _, err = f.Write([]byte(Official)); err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type Info struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Output      string   `json:"output"`
	Tools       []string `json:"tools"`
	Source      string   `json:"source"`
	Enabled     bool     `json:"enabled"`
}

func (base *Registry) Snapshot(packages map[string]string, flags map[string]bool) (*Registry, []Info, error) {
	if base == nil || base.dir != "" {
		dir := ""
		if base != nil {
			dir = base.dir
		}
		fresh, err := Load(dir)
		if err != nil {
			return nil, nil, err
		}
		base = fresh
	}
	all := map[string]Skill{}
	for k, s := range base.skills {
		all[k] = s
	}
	for id, doc := range packages {
		if _, exists := all[id]; exists {
			return nil, nil, fmt.Errorf("skill id conflict: %s", id)
		}
		s, err := parse(doc)
		if err != nil || s.ID != id {
			return nil, nil, fmt.Errorf("invalid installed skill: %s", id)
		}
		s.Source = "installed"
		if doc == strings.ReplaceAll(Official, "\r\n", "\n") {
			s.Source = "official"
		}
		all[id] = s
	}
	var ids []string
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	active := &Registry{skills: map[string]Skill{}}
	infos := make([]Info, 0, len(ids))
	for _, id := range ids {
		s := all[id]
		key := id
		if _, installed := packages[id]; installed {
			key = "zip:" + id
		}
		enabled, ok := flags[key]
		if !ok {
			enabled = s.Source == "builtin" || s.Source == "local"
		}
		infos = append(infos, Info{ID: id, Description: s.Description, Version: s.Version, Output: s.Output, Source: s.Source, Enabled: enabled, Tools: append([]string{}, s.Tools...)})
		if enabled {
			active.skills[id] = s
			active.catalog += id + " — " + s.Description + "\n"
		}
	}
	return active, infos, nil
}
