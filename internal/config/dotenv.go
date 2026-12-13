package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// LoadDotEnv reads KEY=VALUE pairs from path and exports them into the
// process environment. Variables that are already set are not overridden, so
// the real environment always wins over the file. A missing file is not an
// error. It returns the keys it set.
//
// Supported syntax: blank lines, # comments, optional "export " prefix,
// single or double quoted values (double quotes support \n, \t, \" and \\),
// and trailing " # comment" on unquoted values.
func LoadDotEnv(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	vals, err := parseDotEnv(bufio.NewScanner(f))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var set []string
	for _, kv := range vals {
		if _, exists := os.LookupEnv(kv[0]); exists {
			continue
		}
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return set, err
		}
		set = append(set, kv[0])
	}
	return set, nil
}

func parseDotEnv(sc *bufio.Scanner) ([][2]string, error) {
	var out [][2]string
	line := 0
	for sc.Scan() {
		line++
		s := strings.TrimSpace(sc.Text())
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		s = strings.TrimPrefix(s, "export ")
		eq := strings.IndexByte(s, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", line)
		}
		key := strings.TrimSpace(s[:eq])
		val := strings.TrimSpace(s[eq+1:])
		switch {
		case len(val) >= 2 && val[0] == '"' && strings.LastIndexByte(val, '"') > 0:
			val = val[1:strings.LastIndexByte(val, '"')]
			r := strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\"`, `"`, `\\`, `\`)
			val = r.Replace(val)
		case len(val) >= 2 && val[0] == '\'' && strings.LastIndexByte(val, '\'') > 0:
			val = val[1:strings.LastIndexByte(val, '\'')]
		default:
			if i := strings.Index(val, " #"); i >= 0 {
				val = strings.TrimSpace(val[:i])
			}
		}
		out = append(out, [2]string{key, val})
	}
	return out, sc.Err()
}
