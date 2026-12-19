package agent

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed skills/*/SKILL.md
var builtins embed.FS

type Skill struct {
	ID           string
	Version      string
	Description  string
	Output       string
	Tools        []string
	Source       string `yaml:"-"`
	Instructions string `yaml:"-"`
}

type Registry struct {
	skills  map[string]Skill
	catalog string
	dir     string
}

var idPattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")

func Load(dir string) (*Registry, error) {
	r := &Registry{dir: dir, skills: map[string]Skill{}}
	base, err := fs.Sub(builtins, "skills")
	if err != nil {
		return nil, err
	}
	if err = r.add(base, false); err != nil {
		return nil, err
	}
	if dir != "" {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		if err = r.add(root.FS(), true); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *Registry) add(source fs.FS, local bool) error {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := entry.Name() + "/SKILL.md"
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return err
		}
		skill, err := parse(strings.ReplaceAll(string(data), "\r\n", "\n"))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if skill.ID != entry.Name() || r.skills[skill.ID].ID != "" {
			return fmt.Errorf("duplicate or mismatched skill id: %s", path)
		}
		skill.Source = "builtin"
		if local {
			skill.Source = "local"
		}
		r.skills[skill.ID] = skill
		r.catalog += skill.ID + " — " + skill.Description + "\n"
	}
	return nil
}

func parse(raw string) (Skill, error) {
	var s Skill
	header, body, ok := strings.Cut(strings.TrimPrefix(raw, "---\n"), "\n---\n")
	if !ok || !strings.HasPrefix(raw, "---\n") {
		return s, fmt.Errorf("missing front matter")
	}
	decoder := yaml.NewDecoder(strings.NewReader(header))
	decoder.KnownFields(true)
	if err := decoder.Decode(&s); err != nil {
		return s, err
	}
	s.Instructions = strings.TrimSpace(body)
	if !idPattern.MatchString(s.ID) || strings.TrimSpace(s.Version) == "" || strings.TrimSpace(s.Description) == "" || s.Instructions == "" {
		return s, fmt.Errorf("invalid skill metadata or empty instructions")
	}
	switch s.Output {
	case "drafts", "accounts", "allocation":
		if len(s.Tools) > 0 {
			return s, fmt.Errorf("proposal skills cannot invoke tools")
		}
	case "calls":
		if len(s.Tools) == 0 {
			return s, fmt.Errorf("query skill needs tools")
		}
		for _, tool := range s.Tools {
			if !slices.Contains([]string{"query_accounts", "query_transactions", "query_stats"}, tool) {
				return s, fmt.Errorf("unsupported tool %s", tool)
			}
		}
	default:
		return s, fmt.Errorf("unsupported output %s", s.Output)
	}
	return s, nil
}
