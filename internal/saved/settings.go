package saved

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const settingsFile = "settings.json"

type settings struct {
	Model string `json:"model"`
}

func Model(folder string) string {
	if folder == "" {
		return ""
	}
	var s settings
	b, _ := os.ReadFile(filepath.Join(folder, settingsFile))
	json.Unmarshal(b, &s)
	return s.Model
}

func SetModel(folder, name string) error {
	if folder == "" {
		return nil
	}
	b, err := json.Marshal(settings{name})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, settingsFile), b, 0o600)
}
