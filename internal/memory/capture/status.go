package capture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

const maximumUrgent = 500

type Status struct {
	Enabled       bool      `json:"enabled"`
	Read          int       `json:"read"`
	Remaining     int       `json:"remaining"`
	Skipped       int       `json:"skipped"`
	Failed        int       `json:"failed"`
	InUse         int       `json:"in_use"`
	Saved         int       `json:"saved"`
	Reading       string    `json:"reading,omitempty"`
	Waiting       string    `json:"waiting,omitempty"`
	NextAt        time.Time `json:"next_at,omitzero"`
	Problem       string    `json:"problem,omitempty"`
	Urgent        int       `json:"urgent,omitempty"`
	ChatsPerHour  int       `json:"chats_per_hour"`
	FiveHourLimit int       `json:"five_hour_limit"`
	WeeklyLimit   int       `json:"weekly_limit"`
	HoursLeft     float64   `json:"hours_left"`

	Meaning memory.Meaning `json:"search_by_meaning,omitzero"`
}

func (q *Queue) show(ctx context.Context, status Status) error {
	status.HoursLeft = math.Ceil(10*float64(status.Remaining)/float64(status.ChatsPerHour)) / 10
	if status == q.shown {
		return nil
	}
	data, err := json.Marshal(status)
	if err != nil {
		return err
	}
	if err := memory.SaveStatus(ctx, string(data)); err != nil {
		return err
	}
	q.shown = status
	return nil
}

func ReadStatus(ctx context.Context) (*Status, error) {
	data, err := memory.LoadStatus(ctx)
	if err != nil {
		return &Status{}, err
	}
	status := &Status{Waiting: "not started yet"}
	if data != "" {
		status.Waiting = ""
		err = json.Unmarshal([]byte(data), status)
	}
	meaning, failed := memory.ReadMeaning(ctx)
	status.Meaning = meaning
	return status, errors.Join(err, failed)
}

func ReadNow(ctx context.Context, chats int) (*Status, error) {
	if chats < 0 || chats > maximumUrgent {
		return nil, fmt.Errorf("the chats to read now must be between 0 and %d", maximumUrgent)
	}
	if err := memory.SetUrgent(ctx, chats); err != nil {
		return nil, err
	}
	Wake()
	status, err := ReadStatus(ctx)
	status.Urgent = chats
	return status, err
}
