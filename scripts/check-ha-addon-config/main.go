// check-ha-addon-config validates ha-addon/config.yaml against Home Assistant
// Supervisor's manifest and option schema rules. Supervisor silently drops an
// add-on whose config.yaml fails validation, so CI must fail before merge.
package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Copied from Home Assistant Supervisor:
// supervisor/apps/options.py RE_SCHEMA_ELEMENT.
var schemaElementRegex = regexp.MustCompile(`^(?:|bool|email|url|port|device(?:\((?P<filter>subsystem=[a-z]+)\))?|str(?:\((?P<s_min>\d+)?,(?P<s_max>\d+)?\))?|password(?:\((?P<p_min>\d+)?,(?P<p_max>\d+)?\))?|int(?:\((?P<i_min>-?\d+)?,(?P<i_max>-?\d+)?\))?|float(?:\((?P<f_min>-?\d*\.?\d+)?,(?P<f_max>-?\d*\.?\d+)?\))?|match\((?P<match>.*)\)|list\((?P<list>.+)\))\??$`)

var requiredFields = []string{"name", "version", "slug", "description", "arch"}

func checkManifest(data []byte) []string {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return []string{fmt.Sprintf("invalid YAML: %v", err)}
	}

	var issues []string
	for _, field := range requiredFields {
		value, ok := raw[field]
		if !ok || value == nil {
			issues = append(issues, fmt.Sprintf("missing required manifest field %q", field))
		}
	}
	for _, field := range []string{"name", "version", "slug", "description"} {
		if value, ok := raw[field]; ok {
			if s, ok := value.(string); !ok || strings.TrimSpace(s) == "" {
				issues = append(issues, fmt.Sprintf("manifest field %q must be a non-empty string", field))
			}
		}
	}
	if value, ok := raw["arch"]; ok {
		arches, ok := value.([]any)
		if !ok || len(arches) == 0 {
			issues = append(issues, `manifest field "arch" must be a non-empty list`)
		} else {
			for _, arch := range arches {
				if s, ok := arch.(string); !ok || strings.TrimSpace(s) == "" {
					issues = append(issues, `manifest field "arch" must contain strings`)
				}
			}
		}
	}

	optionsRaw, optionsPresent := raw["options"].(map[string]any)
	schemaRaw, schemaPresent := raw["schema"]
	if schemaPresent {
		if schemaMap, ok := schemaRaw.(map[string]any); ok {
			validateSchemaEntries(schemaMap, "schema", &issues)
			if optionsPresent {
				for key := range optionsRaw {
					if _, ok := schemaMap[key]; !ok {
						issues = append(issues, fmt.Sprintf("option %q is not declared in schema", key))
					}
				}
				for key, value := range optionsRaw {
					if schemaEntry, ok := schemaMap[key]; ok {
						validateOptionDefault(key, schemaEntry, value, &issues)
					}
				}
			}
		} else if b, ok := schemaRaw.(bool); !ok || b {
			issues = append(issues, `manifest field "schema" must be a mapping or false`)
		}
	}

	return issues
}

func validateSchemaEntries(entries map[string]any, path string, issues *[]string) {
	if len(entries) == 0 {
		*issues = append(*issues, fmt.Sprintf("%s must not be empty", path))
		return
	}
	for key, raw := range entries {
		validateSchemaEntry(raw, path+"."+key, issues)
	}
}

func validateSchemaEntry(raw any, path string, issues *[]string) {
	switch entry := raw.(type) {
	case string:
		if entry == "" || !schemaElementRegex.MatchString(entry) {
			*issues = append(*issues, fmt.Sprintf("%s has invalid schema type %q", path, entry))
		}
	case []any:
		if len(entry) == 0 {
			*issues = append(*issues, fmt.Sprintf("%s must not be an empty list", path))
			return
		}
		for _, item := range entry {
			validateSchemaEntry(item, path, issues)
		}
	case map[string]any:
		validateSchemaEntries(entry, path, issues)
	default:
		*issues = append(*issues, fmt.Sprintf("%s must be a schema string, list, or mapping", path))
	}
}

func validateOptionDefault(key string, schemaRaw any, value any, issues *[]string) {
	schema, ok := schemaRaw.(string)
	if !ok || schema == "" || !schemaElementRegex.MatchString(schema) {
		return // schema validation already reported this entry.
	}

	groups := schemaGroups(schema)
	base := strings.TrimSuffix(schema, "?")

	switch {
	case base == "bool":
		if _, ok := value.(bool); !ok {
			*issues = append(*issues, fmt.Sprintf("option %q default must be a bool", key))
		}
	case strings.HasPrefix(base, "int"):
		n, ok := value.(int)
		if !ok {
			*issues = append(*issues, fmt.Sprintf("option %q default must be an integer", key))
			return
		}
		checkIntRange(key, n, groups, issues)
	case strings.HasPrefix(base, "float"):
		f, ok := asFloat(value)
		if !ok {
			*issues = append(*issues, fmt.Sprintf("option %q default must be a number", key))
			return
		}
		checkFloatRange(key, f, groups, issues)
	case base == "port":
		n, ok := value.(int)
		if !ok || n < 1 || n > 65535 {
			*issues = append(*issues, fmt.Sprintf("option %q default must be a port (1-65535)", key))
		}
	case strings.HasPrefix(base, "str") || strings.HasPrefix(base, "password"):
		s, ok := value.(string)
		if !ok {
			*issues = append(*issues, fmt.Sprintf("option %q default must be a string", key))
			return
		}
		prefix := "s"
		if strings.HasPrefix(base, "password") {
			prefix = "p"
		}
		checkStringRange(key, s, prefix, groups, issues)
	case base == "email" || base == "url" || strings.HasPrefix(base, "match(") || strings.HasPrefix(base, "device"):
		if _, ok := value.(string); !ok {
			*issues = append(*issues, fmt.Sprintf("option %q default must be a string", key))
		}
	case strings.HasPrefix(base, "list("):
		s, ok := value.(string)
		if !ok {
			*issues = append(*issues, fmt.Sprintf("option %q default must be a string", key))
			return
		}
		allowed := strings.Split(groups["list"], "|")
		if !contains(allowed, s) {
			*issues = append(*issues, fmt.Sprintf("option %q default %q is not one of %s", key, s, strings.Join(allowed, ", ")))
		}
	}
}

func schemaGroups(schema string) map[string]string {
	matches := schemaElementRegex.FindStringSubmatch(schema)
	groups := map[string]string{}
	if len(matches) == 0 {
		return groups
	}
	for i, name := range schemaElementRegex.SubexpNames() {
		if name != "" && i < len(matches) {
			groups[name] = matches[i]
		}
	}
	return groups
}

func checkIntRange(key string, n int, groups map[string]string, issues *[]string) {
	if v := groups["i_min"]; v != "" {
		min, _ := strconv.Atoi(v)
		if n < min {
			*issues = append(*issues, fmt.Sprintf("option %q default %d is below schema minimum %d", key, n, min))
		}
	}
	if v := groups["i_max"]; v != "" {
		max, _ := strconv.Atoi(v)
		if n > max {
			*issues = append(*issues, fmt.Sprintf("option %q default %d is above schema maximum %d", key, n, max))
		}
	}
}

func checkFloatRange(key string, f float64, groups map[string]string, issues *[]string) {
	if v := groups["f_min"]; v != "" {
		min, _ := strconv.ParseFloat(v, 64)
		if f < min {
			*issues = append(*issues, fmt.Sprintf("option %q default %v is below schema minimum %v", key, f, min))
		}
	}
	if v := groups["f_max"]; v != "" {
		max, _ := strconv.ParseFloat(v, 64)
		if f > max {
			*issues = append(*issues, fmt.Sprintf("option %q default %v is above schema maximum %v", key, f, max))
		}
	}
}

func checkStringRange(key, s, prefix string, groups map[string]string, issues *[]string) {
	minKey, maxKey := prefix+"_min", prefix+"_max"
	if v := groups[minKey]; v != "" {
		min, _ := strconv.Atoi(v)
		if len(s) < min {
			*issues = append(*issues, fmt.Sprintf("option %q default length %d is below schema minimum %d", key, len(s), min))
		}
	}
	if v := groups[maxKey]; v != "" {
		max, _ := strconv.Atoi(v)
		if len(s) > max {
			*issues = append(*issues, fmt.Sprintf("option %q default length %d is above schema maximum %d", key, len(s), max))
		}
	}
}

func asFloat(value any) (float64, bool) {
	switch n := value.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func main() {
	path := "ha-addon/config.yaml"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot read %s: %v\n", path, err)
		os.Exit(2)
	}
	issues := checkManifest(data)
	if len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintln(os.Stderr, issue)
		}
		os.Exit(1)
	}
	fmt.Printf("%s: valid Home Assistant add-on manifest\n", path)
}
