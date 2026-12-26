package bundleconfig

import (
	"fmt"
	"os"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/goccy/go-yaml"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (r *Repository) Read(path string) (domain.Profile, error) {
	var profile domain.Profile
	content, err := os.ReadFile(path)
	if err != nil {
		return profile, err
	}
	if err := yaml.UnmarshalWithOptions(content, &profile, yaml.Strict()); err != nil {
		return profile, fmt.Errorf("%s: %w", path, err)
	}
	return profile, nil
}
