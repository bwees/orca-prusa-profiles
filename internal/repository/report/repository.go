package report

import (
	"encoding/json"
	"os"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const filePermission = 0o644

type Repository struct{}

func New() *Repository { return &Repository{} }

func (r *Repository) Write(path string, content any) error {
	encoded, err := json.MarshalIndent(content, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), filePermission)
}

func (r *Repository) ReadLinks(path string) ([]domain.Link, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var links []domain.Link
	return links, json.Unmarshal(content, &links)
}
