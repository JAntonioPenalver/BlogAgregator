package config

import (
"encoding/json"
"fmt"
"os"
"path/filepath"
)

const configFileName = ".gatorconfig.json"

type Config struct {
DbUrl             string `json:"db_url"`
CurrentUserName   string `json:"current_user_name"`
}

func Read() (Config, error) {
filePath, err := getConfigFilePath()
if err != nil {
return Config{}, err
}

data, err := os.ReadFile(filePath)
if err != nil {
return Config{}, fmt.Errorf("couldn't read config file: %w", err)
}

var cfg Config
err = json.Unmarshal(data, &cfg)
if err != nil {
return Config{}, fmt.Errorf("couldn't parse config file: %w", err)
}

return cfg, nil
}

func (c *Config) SetUser(username string) error {
c.CurrentUserName = username
return write(*c)
}

func getConfigFilePath() (string, error) {
homeDir, err := os.UserHomeDir()
if err != nil {
return "", fmt.Errorf("couldn't get home directory: %w", err)
}
return filepath.Join(homeDir, configFileName), nil
}

func write(cfg Config) error {
filePath, err := getConfigFilePath()
if err != nil {
return err
}

data, err := json.MarshalIndent(cfg, "", "  ")
if err != nil {
return fmt.Errorf("couldn't marshal config: %w", err)
}

err = os.WriteFile(filePath, data, 0644)
if err != nil {
return fmt.Errorf("couldn't write config file: %w", err)
}

return nil
}
