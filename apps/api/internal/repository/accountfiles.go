package repository

import (
	"os"
	"path/filepath"
	"strings"
)

type AccountDirective struct {
	Date     string
	Kind     string // open | close
	Account  string
	Currency string
	Booking  string
}

// ReadAccountFiles 解析 account/*.bean 中的 open / close 指令。
func ReadAccountFiles(dataPath string) ([]AccountDirective, error) {
	dir := filepath.Join(dataPath, "account")
	single := SingleFile(dataPath)
	if single {
		dir = dataPath
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []AccountDirective{}, nil
		}
		return nil, err
	}
	directives := make([]AccountDirective, 0)
	for _, entry := range entries {
		if (single && entry.Name() != "index.bean") || entry.IsDir() || !strings.HasSuffix(entry.Name(), ".bean") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(content), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, ";") {
				continue
			}
			fields := strings.Fields(strings.SplitN(line, ";", 2)[0])
			if len(fields) < 3 || (fields[1] != "open" && fields[1] != "close") {
				continue
			}
			d := AccountDirective{Date: fields[0], Kind: fields[1], Account: fields[2]}
			if fields[1] == "open" {
				if len(fields) >= 4 {
					d.Currency = strings.SplitN(strings.Join(fields[3:], ""), "\"", 2)[0]
				}
				if len(fields) > 4 {
					for _, f := range fields[4:] {
						if strings.Contains(f, "FIFO") {
							d.Booking = "fifo"
						}
					}
				}
			}
			directives = append(directives, d)
		}
	}
	return directives, nil
}

type AccountDirectiveLine struct {
	Prefix string // 账户类型前缀，如 Assets
	Line   string // 完整的 open / close 指令文本
}

// AppendAccountDirectiveBatch 按账户类型文件分组批量追加 open / close 指令。
func AppendAccountDirectiveBatch(dataPath string, items []AccountDirectiveLine) error {
	if SingleFile(dataPath) && len(items) > 0 {
		lines := make([]string, len(items))
		for i, item := range items {
			lines[i] = item.Line
		}
		return appendLine(filepath.Join(dataPath, "index.bean"), strings.Join(lines, "\n"))
	}
	if len(items) == 0 {
		return nil
	}
	dir := filepath.Join(dataPath, "account")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	byFile := make(map[string][]string)
	for _, it := range items {
		file := strings.ToLower(it.Prefix) + ".bean"
		byFile[file] = append(byFile[file], it.Line)
	}
	for file, lines := range byFile {
		for _, line := range lines {
			if err := appendLine(filepath.Join(dir, file), line); err != nil {
				return err
			}
		}
	}
	return nil
}

// AppendAccountDirective 追加 open / close 指令到对应账户类型的文件（account/<prefix>.bean）。
func AppendAccountDirective(dataPath, prefix, line string) error {
	if SingleFile(dataPath) {
		return appendLine(filepath.Join(dataPath, "index.bean"), line)
	}
	dir := filepath.Join(dataPath, "account")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return appendLine(filepath.Join(dir, strings.ToLower(prefix)+".bean"), line)
}
