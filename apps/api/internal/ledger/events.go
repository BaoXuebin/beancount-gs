package ledger

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/repository"
)

type Event struct {
	Date        string
	Type        string
	Description string
}

var (
	ErrEvent         = errors.New("事件无效")
	ErrEventNotFound = errors.New("事件不存在")
	eventLineRe      = regexp.MustCompile(`^\s*(\d{4}-\d{2}-\d{2})\s+event\s+"([^"]*)"\s+"([^"]*)"`)
)

func eventsFilePath(l db.Ledger) string {
	return filepath.Join(l.DataPath, "event", "events.bean")
}

func normalizeEvent(ev Event) (Event, error) {
	ev.Date = strings.TrimSpace(ev.Date)
	if _, err := time.Parse("2006-01-02", ev.Date); err != nil {
		return ev, fmt.Errorf("%w：日期格式须为 YYYY-MM-DD", ErrEvent)
	}
	ev.Type = cleanString(strings.Join(strings.Fields(ev.Type), " "))
	ev.Description = cleanString(strings.Join(strings.Fields(ev.Description), " "))
	if ev.Type == "" || ev.Description == "" {
		return ev, fmt.Errorf("%w：类型和描述不能为空", ErrEvent)
	}
	return ev, nil
}

func parseEventLine(line string) (Event, bool) {
	m := eventLineRe.FindStringSubmatch(line)
	if len(m) != 4 {
		return Event{}, false
	}
	return Event{Date: m[1], Type: m[2], Description: m[3]}, true
}

func (s *Service) ListEvents(_ context.Context, l db.Ledger) ([]Event, error) {
	content, err := os.ReadFile(eventsFilePath(l))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Event{}, nil
		}
		return nil, err
	}
	events := make([]Event, 0)
	for _, line := range strings.Split(string(content), "\n") {
		if ev, ok := parseEventLine(line); ok {
			events = append(events, ev)
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Date > events[j].Date })
	return events, nil
}

func (s *Service) CreateEvent(ctx context.Context, l db.Ledger, ev Event, expectedRevision int64, actor Actor) (Event, error) {
	unlock := s.lockLedger(l.ID)
	defer unlock()
	ev, err := normalizeEvent(ev)
	if err != nil {
		return Event{}, err
	}
	if _, err := s.Store.CompareAndBumpRevision(ctx, l.ID, expectedRevision); err != nil {
		return Event{}, err
	}
	if err := s.snapshot(ctx, l, actor, "add_event", ev.Description); err != nil {
		return Event{}, err
	}
	line := fmt.Sprintf("%s event %q %q", ev.Date, ev.Type, ev.Description)
	if err := repository.AppendEvent(l.DataPath, line); err != nil {
		return Event{}, err
	}
	if err := s.audit(ctx, l, actor, "add_event", ev.Description); err != nil {
		return Event{}, err
	}
	return ev, nil
}

func (s *Service) DeleteEvent(ctx context.Context, l db.Ledger, ev Event, expectedRevision int64, actor Actor) error {
	unlock := s.lockLedger(l.ID)
	defer unlock()
	ev, err := normalizeEvent(ev)
	if err != nil {
		return err
	}
	path := eventsFilePath(l)
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrEventNotFound
		}
		return err
	}
	lines := strings.Split(string(content), "\n")
	found := -1
	for i, line := range lines {
		if parsed, ok := parseEventLine(line); ok && parsed == ev {
			found = i
			break
		}
	}
	if found < 0 {
		return ErrEventNotFound
	}
	lines = append(lines[:found], lines[found+1:]...)
	if _, err := s.Store.CompareAndBumpRevision(ctx, l.ID, expectedRevision); err != nil {
		return err
	}
	if err := s.snapshot(ctx, l, actor, "delete_event", ev.Description); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return err
	}
	return s.audit(ctx, l, actor, "delete_event", ev.Description)
}
