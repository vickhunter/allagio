package database

import (
	"context"
	"fmt"
	"time"
)

// LaunchCount is one daily aggregate. It has no caller identity.
type LaunchCount struct {
	Day        string
	Event      string
	Ref        string
	CallerType string
	Count      int64
}

// LaunchReport is the owner view of the counters and the signup refs.
type LaunchReport struct {
	Counts        []LaunchCount
	WaitlistTotal int64
	WaitlistByRef map[string]int64
}

// AddLaunchCount increments one daily bucket by one.
func (d *DB) AddLaunchCount(ctx context.Context, day time.Time, event, ref, caller string) error {
	if d == nil || d.Pool == nil {
		return fmt.Errorf("launch count: no database")
	}
	_, err := d.Pool.Exec(ctx, `
INSERT INTO launch_counters (day, event, ref, caller_type, count)
VALUES ($1::date, $2, $3, $4, 1)
ON CONFLICT (day, event, ref, caller_type)
DO UPDATE SET count = launch_counters.count + 1`, day.UTC().Format("2006-01-02"), event, ref, caller)
	return err
}

// RecordLaunchSignup stores the ref on a signup row and increments the
// signup counter for that day. The row has no IP address and no User-Agent.
func (d *DB) RecordLaunchSignup(ctx context.Context, ref, caller string, at time.Time) error {
	if d == nil || d.Pool == nil {
		return fmt.Errorf("launch signup: no database")
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `INSERT INTO launch_signups (ref) VALUES ($1)`, ref); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
INSERT INTO launch_counters (day, event, ref, caller_type, count)
VALUES ($1::date, 'signup', $2, $3, 1)
ON CONFLICT (day, event, ref, caller_type)
DO UPDATE SET count = launch_counters.count + 1`, at.UTC().Format("2006-01-02"), ref, caller); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// LaunchReport reads the counters and groups signup rows by ref.
func (d *DB) LaunchReport(ctx context.Context) (LaunchReport, error) {
	out := LaunchReport{Counts: []LaunchCount{}, WaitlistByRef: map[string]int64{}}
	if d == nil || d.Pool == nil {
		return out, fmt.Errorf("launch report: no database")
	}
	rows, err := d.Pool.Query(ctx, `
SELECT day, event, ref, caller_type, count
FROM launch_counters
ORDER BY day, event, ref, caller_type`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var day time.Time
		var row LaunchCount
		if err = rows.Scan(&day, &row.Event, &row.Ref, &row.CallerType, &row.Count); err != nil {
			return out, err
		}
		row.Day = day.UTC().Format("2006-01-02")
		out.Counts = append(out.Counts, row)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	err = d.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM launch_signups`).Scan(&out.WaitlistTotal)
	if err != nil {
		return out, err
	}
	refs, err := d.Pool.Query(ctx, `SELECT ref, COUNT(*) FROM launch_signups GROUP BY ref ORDER BY ref`)
	if err != nil {
		return out, err
	}
	defer refs.Close()
	for refs.Next() {
		var ref string
		var n int64
		if err = refs.Scan(&ref, &n); err != nil {
			return out, err
		}
		out.WaitlistByRef[ref] = n
	}
	return out, refs.Err()
}

// OwnerSubjectExists reports whether this issuer and subject already have an owner row.
func (d *DB) OwnerSubjectExists(ctx context.Context, issuer, subject string) (bool, error) {
	var exists bool
	err := d.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM owners WHERE issuer=$1 AND subject=$2)`, issuer, subject).Scan(&exists)
	return exists, err
}
