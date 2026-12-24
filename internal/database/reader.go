package database

import (
	"context"
	"errors"
	"time"

	"github.com/ncruces/go-sqlite3"
)

type Reader struct {
	*sqlite3.Conn
	release func() error
}

func OpenReader(ctx context.Context, home string) (*Reader, error) {
	path, err := Path(home, Data)
	if err != nil {
		return nil, err
	}
	dsn, err := fileURI(path)
	if err != nil {
		return nil, err
	}
	release, err := acquireStorageLock(ctx, home, true)
	if err != nil {
		return nil, err
	}
	conn, err := sqlite3.OpenFlags(dsn+"?mode=ro", sqlite3.OPEN_READONLY|sqlite3.OPEN_URI)
	if err != nil {
		return nil, errors.Join(err, release())
	}
	reader := &Reader{Conn: conn, release: release}
	conn.SetInterrupt(ctx)
	if err := conn.BusyTimeout(5 * time.Second); err != nil {
		return nil, errors.Join(err, reader.Close())
	}
	return reader, nil
}

func (reader *Reader) Close() (err error) {
	defer func() { err = errors.Join(err, reader.release()) }()
	return reader.Conn.Close()
}
