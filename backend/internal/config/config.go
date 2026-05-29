package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	Port        int    `json:"port"`
	Debug       bool   `json:"debug"`
	DataDir     string `json:"data_dir"`
	MaxFileSize int64  `json:"max_file_size"`
	MaxEdges    int    `json:"max_edges"`
}

func DefaultConfig() *Config {
	return &Config{
		Port:        15978,
		Debug:       false,
		DataDir:     "data",
		MaxFileSize: 500 * 1024 * 1024,
		MaxEdges:    600,
	}
}

func LoadFromFile(path string, cfg *Config) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, cfg)
}

func SaveToFile(path string, cfg *Config) error {
	os.MkdirAll(filepath.Dir(path), 0755)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
