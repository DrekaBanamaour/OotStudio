package core

import (
	"context"

	"ootstudio/internal/update"
)

func init() {
	get := func(c *Call) (*update.Updater, error) {
		if c.S.Updater == nil {
			return nil, Errf("unavailable", "this studio does not update itself")
		}
		return c.S.Updater, nil
	}
	op("update_status", read, "The version that runs and the newest published one, as far as is known without looking: update_check looks.", func(_ context.Context, c *Call, _ none) (any, error) {
		u, err := get(c)
		if err != nil {
			return nil, err
		}
		return u.Status(), nil
	})
	op("update_check", read, "Looks on GitHub for a newer version of the studio.", func(ctx context.Context, c *Call, _ none) (any, error) {
		u, err := get(c)
		if err != nil {
			return nil, err
		}
		s, err := u.Check(ctx)
		if err != nil {
			return nil, Errf("no_answer", "%v", err)
		}
		return s, nil
	})
	op("update_install", 0, "Fetches the newest version of the studio, puts it in place and starts it: the studio closes and opens again by itself, with the same project. The version before is kept in data/previous.", func(ctx context.Context, c *Call, _ none) (any, error) {
		u, err := get(c)
		if err != nil {
			return nil, err
		}
		if c.S.Engine.Status().Playing {
			return nil, Errf("busy", "a playtest runs").WithHint("playtest_stop first")
		}
		if err := u.Install(context.WithoutCancel(ctx)); err != nil {
			return nil, Errf("failed", "%v", err)
		}
		return u.Status(), nil
	})
}
