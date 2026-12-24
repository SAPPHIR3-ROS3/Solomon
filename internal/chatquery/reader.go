package chatquery

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/ncruces/go-sqlite3"
)

const (
	readTimeout  = 3 * time.Second
	valueLimit   = 64 << 20
	heapLimit    = 512 << 20
	sqlLimit     = 32 << 10
	expressions  = 200
	compoundSize = 50
)

var errTimeout = fmt.Errorf("the chat query took longer than %s and was stopped; narrow it with a chat, a date range or fewer columns", readTimeout)

type reader struct {
	*database.Reader
	ctx context.Context
}

var errMemory = errors.New("the chat query needed more memory than allowed and was stopped; select fewer long values, or aggregate or filter first")

func read[T any](ctx context.Context, scope Scope, use func(*reader) (*T, error)) (result *T, err error) {
	if !scope.AllProjects && scope.Project == "" {
		return nil, errors.New("no current project; set allProjects to search every project")
	}
	defer func() {
		if failure := recover(); failure != nil {
			result, err = nil, driverPanic(failure)
		}
	}()
	home, err := paths.SolomonHome()
	if err != nil {
		return nil, err
	}
	lease, err := database.BorrowData(ctx, home)
	if err != nil {
		return nil, err
	}
	if err := lease.Close(); err != nil {
		return nil, err
	}
	conn, err := database.OpenReader(ctx, home)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	r := &reader{Reader: conn, ctx: ctx}
	if err := r.restrict(scope); err != nil {
		return nil, err
	}
	return use(r)
}

func driverPanic(failure any) error {
	if err, ok := failure.(error); ok && strings.Contains(err.Error(), "out of memory") {
		return errMemory
	}
	logging.Log(logging.ERROR_LOG_LEVEL, "chat query panicked", logging.LogOptions{Params: map[string]any{"panic": fmt.Sprint(failure), "stack": string(debug.Stack())}})
	return fmt.Errorf("the chat query failed inside the database driver: %v", failure)
}

func (r *reader) restrict(scope Scope) error {
	guard := "guard_" + strings.ToLower(rand.Text()) + "_"
	if err := r.Exec("PRAGMA temp_store = FILE; PRAGMA trusted_schema = OFF;" + viewsSQL(guard, scope)); err != nil {
		return r.failure(err)
	}
	if err := registerAggregates(r.Conn); err != nil {
		return err
	}
	if err := r.Exec("PRAGMA query_only = ON"); err != nil {
		return r.failure(err)
	}
	r.HardHeapLimit(heapLimit)
	r.Limit(sqlite3.LIMIT_LENGTH, valueLimit)
	r.Limit(sqlite3.LIMIT_SQL_LENGTH, sqlLimit)
	r.Limit(sqlite3.LIMIT_EXPR_DEPTH, expressions)
	r.Limit(sqlite3.LIMIT_COMPOUND_SELECT, compoundSize)
	r.Limit(sqlite3.LIMIT_ATTACHED, 0)
	tables, err := r.tableNames()
	if err != nil {
		return err
	}
	return r.SetAuthorizer(authorizer(guard, tables))
}

func (r *reader) tableNames() (map[string]bool, error) {
	tables := map[string]bool{}
	err := r.each("SELECT lower(name) FROM sqlite_schema", nil, func(statement *sqlite3.Stmt) (bool, error) {
		tables[statement.ColumnText(0)] = true
		return true, nil
	})
	return tables, err
}

func authorizer(guard string, tables map[string]bool) func(sqlite3.AuthorizerActionCode, string, string, string, string) sqlite3.AuthorizerReturnCode {
	return func(action sqlite3.AuthorizerActionCode, name, detail, _, inner string) sqlite3.AuthorizerReturnCode {
		switch action {
		case sqlite3.AUTH_SELECT, sqlite3.AUTH_RECURSIVE:
			return sqlite3.AUTH_OK
		case sqlite3.AUTH_FUNCTION:
			if !deniedFunctions[strings.ToLower(detail)] {
				return sqlite3.AUTH_OK
			}
		case sqlite3.AUTH_READ:
			if readableTables[strings.ToLower(name)] || strings.HasPrefix(name, guard) || strings.HasPrefix(inner, guard) {
				return sqlite3.AUTH_OK
			}
			table := strings.ToLower(name)
			if detail == "" && !tables[table] && !strings.HasPrefix(table, "sqlite_") && !strings.HasPrefix(table, "pragma_") {
				return sqlite3.AUTH_OK
			}
		}
		return sqlite3.AUTH_DENY
	}
}

var readableTables = map[string]bool{
	"chats": true, "messages": true, "tool_calls": true, "json_each": true, "json_tree": true,
}

var deniedFunctions = map[string]bool{
	"load_extension": true, "readfile": true, "writefile": true, "edit": true, "fts3_tokenizer": true, "sqlite_log": true,
}

func (r *reader) each(query string, arguments map[string]any, visit func(*sqlite3.Stmt) (bool, error)) error {
	return r.run(query, arguments, func(*sqlite3.Stmt) {}, visit)
}

func (r *reader) run(query string, arguments map[string]any, prepared func(*sqlite3.Stmt), visit func(*sqlite3.Stmt) (bool, error)) error {
	limited, cancel := context.WithTimeout(r.ctx, readTimeout)
	defer cancel()
	defer r.SetInterrupt(r.SetInterrupt(limited))
	statement, tail, err := r.Prepare(query)
	if err != nil {
		return r.failure(err)
	}
	if statement == nil {
		return errors.New("empty SQL statement")
	}
	defer statement.Close()
	if strings.TrimSpace(tail) != "" {
		extra, _, err := r.Prepare(tail)
		if extra != nil {
			extra.Close()
		}
		if extra != nil || err != nil {
			return errors.New("only one SQL statement is allowed")
		}
	}
	if !statement.ReadOnly() {
		return errors.New("only SELECT statements are allowed")
	}
	for index := 1; index <= statement.BindCount(); index++ {
		value, ok := arguments[strings.TrimLeft(statement.BindName(index), ":")]
		if !ok {
			return errors.New("SQL parameters are not supported; write the values in the query")
		}
		if err := bind(statement, index, value); err != nil {
			return err
		}
	}
	prepared(statement)
	for statement.Step() {
		more, err := visit(statement)
		if err != nil || !more {
			return err
		}
	}
	return r.failure(statement.Err())
}

func bind(statement *sqlite3.Stmt, index int, value any) error {
	switch value := value.(type) {
	case string:
		return statement.BindText(index, value)
	case int:
		return statement.BindInt(index, value)
	default:
		return fmt.Errorf("unsupported SQL argument %T", value)
	}
}

func (r *reader) failure(err error) error {
	if err == nil {
		return nil
	}
	if r.ctx.Err() != nil {
		return r.ctx.Err()
	}
	if errors.Is(r.GetInterrupt().Err(), context.DeadlineExceeded) {
		return errTimeout
	}
	if errors.Is(err, sqlite3.AUTH) || strings.Contains(err.Error(), "prohibited") {
		return fmt.Errorf("only SELECT on the views chats, messages and tool_calls is allowed: %w", err)
	}
	return err
}
