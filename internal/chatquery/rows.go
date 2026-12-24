package chatquery

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ncruces/go-sqlite3"
)

const (
	defaultRows  = 100
	maximumRows  = 1000
	maximumCell  = 4000
	maximumBytes = 200 << 10
)

type Rows struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated string   `json:"truncated,omitempty"`
}

func Query(ctx context.Context, scope Scope, query string, limit int) (*Rows, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("empty SQL query")
	}
	return read(ctx, scope, func(r *reader) (*Rows, error) {
		return r.rows(query, nil, clamp(limit, defaultRows, maximumRows))
	})
}

func (r *reader) rows(query string, arguments map[string]any, limit int) (*Rows, error) {
	result := &Rows{Columns: []string{}, Rows: [][]any{}}
	size, shortened := 0, false
	err := r.run(query, arguments, func(statement *sqlite3.Stmt) {
		for column := range statement.ColumnCount() {
			result.Columns = append(result.Columns, statement.ColumnName(column))
		}
	}, func(statement *sqlite3.Stmt) (bool, error) {
		if len(result.Rows) == limit {
			result.Truncated = fmt.Sprintf("only the first %d rows are shown; aggregate, filter or raise limit (maximum %d)", limit, maximumRows)
			return false, nil
		}
		row := make([]any, statement.ColumnCount())
		for column := range row {
			value, bytes, cut := cell(statement, column)
			row[column] = value
			size += bytes
			shortened = shortened || cut
		}
		if size > maximumBytes {
			result.Truncated = fmt.Sprintf("only the first %d rows are shown: the result is larger than %d KB", len(result.Rows), maximumBytes>>10)
			return false, nil
		}
		result.Rows = append(result.Rows, row)
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	if shortened {
		note := fmt.Sprintf("values longer than %d bytes were cut; use substr() to read the rest", maximumCell)
		result.Truncated = strings.TrimPrefix(result.Truncated+"; "+note, "; ")
	}
	return result, nil
}

func cell(statement *sqlite3.Stmt, column int) (value any, size int, cut bool) {
	switch statement.ColumnType(column) {
	case sqlite3.INTEGER:
		return statement.ColumnInt64(column), 8, false
	case sqlite3.FLOAT:
		return statement.ColumnFloat(column), 8, false
	case sqlite3.TEXT:
		text := statement.ColumnRawText(column)
		if len(text) > maximumCell {
			text, cut = text[:maximumCell], true
			for len(text) > 0 && !utf8.RuneStart(text[len(text)-1]) {
				text = text[:len(text)-1]
			}
			text = text[:len(text)-1]
		}
		return string(text), len(text), cut
	case sqlite3.BLOB:
		blob := statement.ColumnRawBlob(column)
		if len(blob) > maximumCell {
			blob, cut = blob[:maximumCell], true
		}
		return base64.StdEncoding.EncodeToString(blob), len(blob), cut
	default:
		return nil, 4, false
	}
}
