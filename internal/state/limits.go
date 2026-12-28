package state

import (
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"time"
)

// The limits of the member's subscription that Tally keeps, by Claude
// Code's own names for them.
const (
	FiveHours = "five_hour"
	Week      = "seven_day"
)

// Limit is the newest value of one limit, as Claude Code reported it.
type Limit struct {
	PercentUsed float64   `json:"percent_used"`
	ResetsAt    time.Time `json:"resets_at"`
	// ReadAt is when Tally got it.
	ReadAt time.Time `json:"read_at"`
}

// Valid says if the percentage is one and the reset time is known.
func (l Limit) Valid() bool {
	return l.PercentUsed >= 0 && l.PercentUsed <= 100 && !l.ResetsAt.IsZero()
}

type limitsFile struct {
	V      int              `json:"v"`
	Limits map[string]Limit `json:"limits"`
}

func (d Dir) limitsPath() string { return filepath.Join(d.root, "limits.json") }

// Limits reads the kept limits, by their names. A file that cannot be read,
// or that is no limits file, counts as none: it holds no sums, so nothing is
// lost with it, and the page has the rest.
func (d Dir) Limits() map[string]Limit {
	data, err := readPrivate(d.limitsPath())
	if err != nil {
		return nil
	}
	var file limitsFile
	if err := json.Unmarshal(data, &file); err != nil || file.V != Version {
		return nil
	}
	for _, l := range file.Limits {
		if !l.Valid() {
			return nil
		}
	}
	return file.Limits
}

// SetLimits puts each given limit in the place of the kept one of its name.
// The others stay as they are.
func (d Dir) SetLimits(limits map[string]Limit) error {
	if err := d.ensure(); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(d.root, "limits.lock"), lockWait)
	if err != nil {
		return err
	}
	defer unlock()
	kept := d.Limits()
	if kept == nil {
		kept = map[string]Limit{}
	}
	for name, l := range limits {
		kept[name] = l
	}
	data, err := json.Marshal(limitsFile{V: Version, Limits: kept}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("write the limits: %w", err)
	}
	if err := writePrivate(d.limitsPath(), append(data, '\n')); err != nil {
		return fmt.Errorf("write the limits: %w", err)
	}
	return nil
}
