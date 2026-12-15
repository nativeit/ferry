package cookies

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

type colInfo struct {
	typ     string
	notNull bool
	hasDflt bool
	pk      bool
}

func columnInfo(db *sql.DB, table string) (map[string]colInfo, error) {
	rows, err := db.Query(`SELECT name, type, "notnull", dflt_value IS NOT NULL, pk FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]colInfo{}
	for rows.Next() {
		var name string
		var ci colInfo
		if err := rows.Scan(&name, &ci.typ, &ci.notNull, &ci.hasDflt, &ci.pk); err != nil {
			return nil, err
		}
		out[name] = ci
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("table %s not found", table)
	}
	return out, rows.Err()
}

// buildInsert inserts the known values for columns that exist, and fills any
// other NOT NULL column without a default with a zero value, so the insert
// survives schema changes between browser versions.
func buildInsert(table string, info map[string]colInfo, vals map[string]any) (string, []any) {
	var cols []string
	for name, ci := range info {
		if _, ok := vals[name]; ok || (ci.notNull && !ci.hasDflt && !ci.pk) {
			cols = append(cols, name)
		}
	}
	sort.Strings(cols)
	args := make([]any, len(cols))
	for i, name := range cols {
		if v, ok := vals[name]; ok {
			args[i] = v
		} else if strings.Contains(strings.ToUpper(info[name].typ), "INT") {
			args[i] = 0
		} else {
			args[i] = ""
		}
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = `"` + c + `"`
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(quoted, ", "),
		strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ")), args
}
