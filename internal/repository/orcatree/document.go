package orcatree

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

const (
	fileExtension    = ".json"
	fieldPrinters    = "compatible_printers"
	fieldPrints      = "compatible_prints"
	fieldInherits    = "inherits"
	fieldInclude     = "include"
	fieldName        = "name"
	fieldRenamed     = "renamed_from"
	fieldInstance    = "instantiation"
	fieldType        = "type"
	fieldFrom        = "from"
	systemOrigin     = "system"
	instantiated     = "true"
	notInstantiated  = "false"
	modelType        = "machine_model"
	modelList        = "machine_model_list"
	listSeparator    = ";"
	filePermission   = 0o644
	folderPermission = 0o755
)

type layout struct {
	kind   domain.Kind
	folder string
	list   string
	root   string
}

var layouts = []layout{
	{kind: domain.KindPrint, folder: "process", list: "process_list", root: "fdm_process_common"},
	{kind: domain.KindFilament, folder: "filament", list: "filament_list", root: "fdm_filament_common"},
	{kind: domain.KindPrinter, folder: "machine", list: "machine_list", root: "fdm_machine_common"},
}

type indexEntry struct {
	Name    string `json:"name"`
	SubPath string `json:"sub_path"`
}

type field struct {
	key   string
	value any
}

type document []field

func (d document) MarshalJSON() ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	for i, field := range d {
		if i > 0 {
			buffer.WriteByte(',')
		}
		for j, part := range []any{field.key, field.value} {
			if j > 0 {
				buffer.WriteByte(':')
			}
			if err := encode(&buffer, part); err != nil {
				return nil, err
			}
		}
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

func encode(buffer *bytes.Buffer, value any) error {
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func writeJSON(path string, content document) error {
	raw, err := content.MarshalJSON()
	if err != nil {
		return err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, raw, "", "    "); err != nil {
		return err
	}
	indented.WriteByte('\n')
	return os.WriteFile(path, indented.Bytes(), filePermission)
}

func readJSON[T any](path string) (T, error) {
	var content T
	raw, err := os.ReadFile(path)
	if err != nil {
		return content, err
	}
	if err := json.Unmarshal(raw, &content); err != nil {
		return content, fmt.Errorf("%s: %w", path, err)
	}
	return content, nil
}

func textList(value any) []string {
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case []any:
		texts := make([]string, len(typed))
		for i, item := range typed {
			texts[i] = fmt.Sprint(item)
		}
		return texts
	}
	return nil
}

func settingFields(settings domain.Settings) document {
	keys := make([]string, 0, len(settings))
	for key := range settings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	fields := make(document, len(keys))
	for i, key := range keys {
		var value any = append([]string{}, settings[key]...)
		if !schema.OrcaSlicer[key].IsList() && len(settings[key]) == 1 {
			value = settings[key][0]
		}
		fields[i] = field{key: key, value: value}
	}
	return fields
}

func copyFile(from, to string) error {
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), folderPermission); err != nil {
		return err
	}
	return os.WriteFile(to, content, filePermission)
}
