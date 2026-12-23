package mount

import (
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/matapao/indre/port"
	"github.com/matapao/indre/wire"
)

func TestRateRejectsWholePublication(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var table Table
		publisher := open(t, &table, "app", "alone", "topic.x")
		both := open(t, &table, "app", "topic.*", "topic.>")
		// Leave one frame in the budget, enough for the publication alone.
		for range 8191 {
			if err := publisher.Publish(1, port.Frame{}); err != nil {
				t.Fatal(err)
			}
		}
		if err := publisher.Publish(2, port.Frame{}); !errors.Is(err, ErrLimit) {
			t.Fatalf("partial broadcast admitted: %v", err)
		}
		quiet(t, both)
		if err := publisher.Publish(1, port.Frame{}); err != nil {
			t.Fatalf("rejected broadcast consumed the remaining frame: %v", err)
		}
	})
}

func TestFanoutRate(t *testing.T) {
	for _, tc := range []struct {
		name         string
		size, rounds int
	}{
		{"frames", 0, 64},         // 128 x 64 = 8192 frames per application
		{"bytes", wire.Window, 8}, // 128 x 8 x 64 KiB = 64 MiB per application
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var table Table
				f := port.Frame{Bytes: make([]byte, tc.size)}
				// Each installation gets a full application budget even after the
				// previous one hits its limit. Together four use the host's budget.
				for app := range 4 {
					installation := strconv.Itoa(app)
					var sessions []*Session
					for n := range OwnSessions {
						names := []string{">", "topic.*", "topic.>", "*.x", "topic.x", ">", "*.x", "topic.*"}
						if n == 0 {
							names[0] = "topic.x"
						}
						sessions = append(sessions, open(t, &table, installation, names...))
					}
					sender := sessions[0]
					for round := range tc.rounds {
						if err := sender.Publish(1, f); err != nil {
							t.Fatalf("app %d, round %d: %v", app, round, err)
						}
						for i, s := range sessions {
							want := 8
							if i == 0 {
								want--
							}
							if len(s.In()) != want {
								t.Fatalf("session %d got %d frames", i, len(s.In()))
							}
							for range want {
								<-s.In()
							}
						}
					}
					if err := sender.Publish(1, f); !errors.Is(err, ErrLimit) {
						t.Fatalf("app %d exceeded rate: %v", app, err)
					}
					for _, s := range sessions {
						quiet(t, s)
						s.Close()
					}
					one := open(t, &table, installation, "single")
					if err := one.Publish(1, f); !errors.Is(err, ErrLimit) {
						t.Fatalf("app %d got a fresh budget by reopening: %v", app, err)
					}
				}
				last := open(t, &table, "last", "topic.x", "topic.*")
				if err := last.Publish(1, f); !errors.Is(err, ErrLimit) {
					t.Fatalf("host exceeded rate: %v", err)
				}
				quiet(t, last)
				<-time.After(time.Second) // only the synctest clock advances
				if err := last.Publish(1, f); err != nil {
					t.Fatal(err)
				}
				received(t, last, string(f.Bytes), 2)
			})
		})
	}
}
