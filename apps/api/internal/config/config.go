package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Port          int    `yaml:"port"`
	DBPath        string `yaml:"db_path"`
	DataRoot      string `yaml:"data_root"`
	TemplateDir   string `yaml:"template_dir"`
	PublicURL     string `yaml:"public_url"`
	SessionCookie string `yaml:"session_cookie"`
	HTTPProxy     string `yaml:"http_proxy"`
	AIProvider    string `yaml:"ai_provider"`
	AIAPIKey      string `yaml:"ai_api_key"`
	AIModel       string `yaml:"ai_model"`
	AIBaseURL     string `yaml:"ai_base_url"`
}

// Defaults 返回默认配置。
func Defaults() Config {
	return Config{
		Port:          10000,
		DBPath:        "data/beancount-gs.db",
		DataRoot:      "data",
		TemplateDir:   "../../template",
		PublicURL:     "http://localhost:10000",
		SessionCookie: "bgs_session",
	}
}

const defaultFile = `# Beanly 豆记 服务配置
port: 10000
db_path: data/beancount-gs.db
data_root: data
template_dir: ../../template
public_url: http://localhost:10000
session_cookie: bgs_session

# 出站 HTTP 代理（可选）：访问 AI 服务超时时使用，
# 例如本地代理 http://127.0.0.1:7890
http_proxy: ""


# AI（可选；provider: openai | compatible | ollama | deepseek，
# deepseek 与 ollama 可不填 ai_base_url，会自动使用官方默认端点）
ai_provider: ""
ai_api_key: ""
ai_model: ""
ai_base_url: ""
`

// Load 读取配置文件；文件不存在时自动生成默认配置并返回默认值。
func Load(path string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if werr := os.WriteFile(path, []byte(defaultFile), 0o644); werr != nil {
				return cfg, fmt.Errorf("创建配置文件 %s 失败: %w", path, werr)
			}
			return Defaults(), nil
		}
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("解析配置文件 %s 失败: %w", path, err)
	}
	cfg.applyDefaults()
	return cfg, nil
}

// applyDefaults 为空字段补默认值，允许配置文件只写需要覆盖的项。
func (c *Config) applyDefaults() {
	def := Defaults()
	if c.Port == 0 {
		c.Port = def.Port
	}
	if c.DBPath == "" {
		c.DBPath = def.DBPath
	}
	if c.DataRoot == "" {
		c.DataRoot = def.DataRoot
	}
	if c.TemplateDir == "" {
		c.TemplateDir = def.TemplateDir
	}
	if c.PublicURL == "" {
		c.PublicURL = fmt.Sprintf("http://localhost:%d", c.Port)
	}
	if c.SessionCookie == "" {
		c.SessionCookie = def.SessionCookie
	}
}
