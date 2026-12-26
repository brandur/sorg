package fileutil

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// ParseTOMLFile parses a TOML file into v.
func ParseTOMLFile(source string, v any) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("error reading file: %w", err)
	}

	if err := toml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("error unmarshaling TOML: %w", err)
	}
	return nil
}

// ParseTOMLFrontmatter parses a file's TOML frontmatter (between `+++` lines
// at its top) into v, and returns the rest of the file.
func ParseTOMLFrontmatter(source string, v any) ([]byte, error) {
	data, err := os.ReadFile(source)
	if err != nil {
		return nil, fmt.Errorf("error reading file: %w", err)
	}

	frontmatter, content, err := splitFrontmatter(data)
	if err != nil {
		return nil, err
	}

	if err := toml.Unmarshal(frontmatter, v); err != nil {
		return nil, fmt.Errorf("error unmarshaling TOML frontmatter: %w", err)
	}
	return content, nil
}

var errBadFrontmatter = errors.New("error splitting TOML frontmatter")

func splitFrontmatter(data []byte) ([]byte, []byte, error) {
	parts := bytes.Split(data, []byte("+++\n"))

	switch {
	case len(parts) > 1 && !bytes.Equal(parts[0], []byte("")):
		return nil, nil, errBadFrontmatter
	case len(parts) == 2:
		return nil, bytes.TrimSpace(parts[1]), nil
	case len(parts) == 3:
		return bytes.TrimSpace(parts[1]), bytes.TrimSpace(parts[2]), nil
	}

	return nil, bytes.TrimSpace(parts[0]), nil
}
