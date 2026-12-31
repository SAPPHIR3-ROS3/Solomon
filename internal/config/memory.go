package config

const (
	DefaultMemoryChatsPerHour  = 2
	DefaultMemoryFiveHourLimit = 60
	DefaultMemoryWeeklyLimit   = 80
)

type MemorySettings struct {
	Model         string `toml:"model,omitempty"`
	Capture       *bool  `toml:"capture,omitempty"`
	ChatsPerHour  *int   `toml:"chats_per_hour,omitempty"`
	FiveHourLimit *int   `toml:"five_hour_limit,omitempty"`
	WeeklyLimit   *int   `toml:"weekly_limit,omitempty"`
	ByMeaning     *bool  `toml:"search_by_meaning,omitempty"`
}

type MemoryCapture struct {
	Enabled       bool
	ChatsPerHour  int
	FiveHourLimit int
	WeeklyLimit   int
}

func (r *Root) MemoryByMeaning() bool {
	return r != nil && r.Memory.ByMeaning != nil && *r.Memory.ByMeaning
}

func (r *Root) MemoryCapture() MemoryCapture {
	if r == nil {
		r = &Root{}
	}
	number := func(value *int, fallback, highest int) int {
		if value == nil {
			return fallback
		}
		return min(max(*value, 1), highest)
	}
	return MemoryCapture{
		Enabled:       r.Memory.Capture != nil && *r.Memory.Capture,
		ChatsPerHour:  number(r.Memory.ChatsPerHour, DefaultMemoryChatsPerHour, 60),
		FiveHourLimit: number(r.Memory.FiveHourLimit, DefaultMemoryFiveHourLimit, 100),
		WeeklyLimit:   number(r.Memory.WeeklyLimit, DefaultMemoryWeeklyLimit, 100),
	}
}
