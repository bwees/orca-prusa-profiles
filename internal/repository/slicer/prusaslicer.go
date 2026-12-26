package slicer

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	folderPermission = 0o755
	filePermission   = 0o644
	prusaConfig      = "prusa.ini"
	prusaOutput      = "prusa.gcode"
	prusaData        = "prusa-data"
)

type PrusaSlicer struct{ binary string }

func NewPrusaSlicer(binary string) *PrusaSlicer { return &PrusaSlicer{binary: binary} }

func (s *PrusaSlicer) Slice(ctx context.Context, settings domain.Values, center, model, directory string) (string, error) {
	lines := make([]string, 0, len(settings))
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		lines = append(lines, key+" = "+settings[key]+"\n")
	}
	config, data := filepath.Join(directory, prusaConfig), filepath.Join(directory, prusaData)
	if err := os.MkdirAll(data, folderPermission); err != nil {
		return "", err
	}
	if err := os.WriteFile(config, []byte(strings.Join(lines, "")), filePermission); err != nil {
		return "", err
	}
	output := filepath.Join(directory, prusaOutput)
	return output, run(ctx, s.binary, "--datadir", data, "--load", config, "--binary-gcode=0", "--export-gcode",
		"--center", center, "--output", output, model)
}

func run(ctx context.Context, binary string, arguments ...string) error {
	output, err := exec.CommandContext(ctx, binary, arguments...).CombinedOutput()
	if err != nil {
		const visible = 1500
		return fmt.Errorf("%s: %w: %s", filepath.Base(binary), err, output[max(0, len(output)-visible):])
	}
	return nil
}
