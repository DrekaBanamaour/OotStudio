package core

import "context"

func init() {
	op("event_list", read, "The game's own events (cutscenes, conversations, scene changes) by name, filtered by part of it: what game_event starts, and a song's event.", func(ctx context.Context, c *Call, in struct {
		Match string `json:"match"`
		Limit int    `json:"limit" doc:"200 when left out, 20000 at most."`
	}) (any, error) {
		l, err := c.S.Engine.Events(ctx)
		if err != nil {
			return nil, err
		}
		if in.Limit <= 0 {
			in.Limit = 200
		}
		out, n := []string{}, 0
		for _, e := range l {
			if in.Match == "" || matches(in.Match, e) {
				if n++; len(out) < min(in.Limit, 20000) {
					out = append(out, e)
				}
			}
		}
		return map[string]any{"total": n, "events": out}, nil
	})
}
