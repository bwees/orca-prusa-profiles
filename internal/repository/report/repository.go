package report

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	filePermission      = 0o644
	directoryPermission = 0o755
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (r *Repository) Write(path string, content any) error {
	encoded, err := json.MarshalIndent(content, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), filePermission)
}

func (r *Repository) WriteFiles(directory string, files map[string]string) error {
	if err := os.MkdirAll(directory, directoryPermission); err != nil {
		return err
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), filePermission); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) ReadLinks(path string) ([]domain.Link, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var links []domain.Link
	return links, json.Unmarshal(content, &links)
}
