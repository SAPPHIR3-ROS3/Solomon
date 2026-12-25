package chatstore

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"sync"
)

const parallelRows = 48

type storedRow struct {
	stream, role, content, metadata string
}

func scanMessageRows(rows *sql.Rows) ([]storedRow, error) {
	defer rows.Close()
	var result []storedRow
	for rows.Next() {
		var row storedRow
		if err := rows.Scan(&row.stream, &row.role, &row.content, &row.metadata); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (row storedRow) decode(home string) (Message, error) {
	var metadata messageMetadata
	if err := json.Unmarshal([]byte(row.metadata), &metadata); err != nil {
		return Message{}, err
	}
	message := metadata.Message
	message.Role, message.Content = row.role, row.content
	var err error
	if message.ToolImages, err = restoreAttachments(home, metadata.Images); err != nil {
		return Message{}, err
	}
	message.MediaPreviews, err = restoreAttachments(home, metadata.Media)
	return message, err
}

func decodeMessageRows(home string, rows []storedRow) ([]Message, error) {
	messages := make([]Message, len(rows))
	workers := 1
	if len(rows) >= parallelRows {
		workers = min(8, runtime.GOMAXPROCS(0))
	}
	failures := make([]error, workers)
	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			for index := worker; index < len(rows); index += workers {
				message, err := rows[index].decode(home)
				if err != nil {
					failures[worker] = err
					return
				}
				messages[index] = message
			}
		})
	}
	group.Wait()
	return messages, errors.Join(failures...)
}

func fillStreams(home string, session *Session, rows []storedRow) error {
	messages, err := decodeMessageRows(home, rows)
	if err != nil {
		return err
	}
	streams := make(map[string]*[]Message)
	for _, stream := range streamsFor(session) {
		streams[stream.name] = stream.messages
	}
	for index, row := range rows {
		target, ok := streams[row.stream]
		if !ok {
			return fmt.Errorf("unknown stream %q", row.stream)
		}
		*target = append(*target, messages[index])
	}
	return nil
}
