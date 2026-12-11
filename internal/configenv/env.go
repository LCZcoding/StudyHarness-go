package configenv

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Values holds settings from an optional local configuration file.
type Values map[string]string

var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Load reads a local configuration file and reports syntax errors without exposing values.
func Load(path string) (Values, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := make(Values)
	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := scanner.Text()
		if lineNumber == 1 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, found := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if !found || !envNamePattern.MatchString(name) {
			return nil, fmt.Errorf("%s 第 %d 行需要使用 KEY=VALUE 格式", path, lineNumber)
		}

		value = strings.TrimSpace(value)
		if len(value) > 0 && (value[0] == '\'' || value[0] == '"') {
			if len(value) == 1 || value[len(value)-1] != value[0] {
				return nil, fmt.Errorf("%s 第 %d 行的引号未闭合", path, lineNumber)
			}
			value = value[1 : len(value)-1]
		}
		values[name] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取 %s: %w", path, err)
	}
	return values, nil
}

// Get gives process variables precedence, including explicitly empty values.
func (local Values) Get(name string) string {
	if value, exists := os.LookupEnv(name); exists {
		return value
	}
	return local[name]
}

func (local Values) Text(name, fallback string) string {
	if value := strings.TrimSpace(local.Get(name)); value != "" {
		return value
	}
	return fallback
}

func (local Values) Bool(name string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(local.Get(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", name)
	}
	return value, nil
}
