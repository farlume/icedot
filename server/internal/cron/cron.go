// Package cron parses standard 5-field cron expressions (minute hour dom month dow)
// and computes the next matching timestamp.
package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Spec is a parsed 5-field cron schedule.
type Spec struct {
	Raw     string
	Minute  uint64 // bits 0..59
	Hour    uint32 // bits 0..23
	Dom     uint32 // bits 1..31
	Month   uint16 // bits 1..12
	Dow     uint8  // bits 0..6 (0 = Sunday)
	DomWild bool
	DowWild bool
}

var macros = map[string]string{
	"@hourly":  "0 * * * *",
	"@daily":   "0 0 * * *",
	"@weekly":  "0 0 * * 0",
	"@monthly": "0 0 1 * *",
}

// Parse parses a standard 5-field cron expression or shortcut (@hourly/@daily/@weekly/@monthly).
func Parse(expr string) (*Spec, error) {
	raw := strings.TrimSpace(expr)
	if raw == "" {
		return nil, fmt.Errorf("cron 表达式不能为空")
	}
	if expanded, ok := macros[strings.ToLower(raw)]; ok {
		expr = expanded
	} else {
		expr = raw
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron 表达式需要 5 段（分 时 日 月 周），当前为 %d 段", len(fields))
	}
	minBits, err := parseField(fields[0], 0, 59, false)
	if err != nil {
		return nil, fmt.Errorf("分钟字段无效：%w", err)
	}
	hourBits, err := parseField(fields[1], 0, 23, false)
	if err != nil {
		return nil, fmt.Errorf("小时字段无效：%w", err)
	}
	domBits, err := parseField(fields[2], 1, 31, false)
	if err != nil {
		return nil, fmt.Errorf("日期字段无效：%w", err)
	}
	monBits, err := parseField(fields[3], 1, 12, false)
	if err != nil {
		return nil, fmt.Errorf("月份字段无效：%w", err)
	}
	dowBits, err := parseField(fields[4], 0, 7, true)
	if err != nil {
		return nil, fmt.Errorf("星期字段无效：%w", err)
	}
	// Map 7 (Sunday) to bit 0.
	if dowBits&(1<<7) != 0 {
		dowBits |= 1
		dowBits &^= 1 << 7
	}
	return &Spec{
		Raw:     raw,
		Minute:  minBits,
		Hour:    uint32(hourBits),
		Dom:     uint32(domBits),
		Month:   uint16(monBits),
		Dow:     uint8(dowBits),
		DomWild: fields[2] == "*",
		DowWild: fields[4] == "*",
	}, nil
}

func parseField(field string, min, max int, isDow bool) (uint64, error) {
	var bits uint64
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return 0, fmt.Errorf("空项")
		}
		step := 1
		if base, stepStr, hasStep := strings.Cut(part, "/"); hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n <= 0 {
				return 0, fmt.Errorf("无效步长 %q", stepStr)
			}
			step = n
			part = base
		}
		var start, end int
		switch {
		case part == "*":
			start, end = min, max
			if isDow {
				end = 6
			}
		case strings.Contains(part, "-"):
			a, b, _ := strings.Cut(part, "-")
			var err error
			start, err = strconv.Atoi(a)
			if err != nil {
				return 0, fmt.Errorf("无效起始值 %q", a)
			}
			end, err = strconv.Atoi(b)
			if err != nil {
				return 0, fmt.Errorf("无效结束值 %q", b)
			}
			if start < min || end > max || start > end {
				return 0, fmt.Errorf("范围 %d-%d 超出 %d..%d", start, end, min, max)
			}
		default:
			v, err := strconv.Atoi(part)
			if err != nil {
				return 0, fmt.Errorf("无效数值 %q", part)
			}
			if v < min || v > max {
				return 0, fmt.Errorf("数值 %d 超出 %d..%d", v, min, max)
			}
			start, end = v, v
			if strings.Contains(field, "/") && step > 1 {
				end = max
				if isDow {
					end = 6
				}
			}
		}
		for v := start; v <= end; v += step {
			bits |= 1 << uint(v)
		}
	}
	if bits == 0 {
		return 0, fmt.Errorf("无匹配值")
	}
	return bits, nil
}

// Next returns the first time strictly after after that matches the spec, in after's location.
func (s *Spec) Next(after time.Time) (time.Time, error) {
	t := after.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)
	for !t.After(limit) {
		if s.Month&(1<<uint(t.Month())) == 0 {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !s.matchDay(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if s.Hour&(1<<uint(t.Hour())) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}
		if s.Minute&(1<<uint(t.Minute())) == 0 {
			t = t.Add(time.Minute)
			continue
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("5 年内没有匹配的触发时间")
}

func (s *Spec) matchDay(t time.Time) bool {
	domOK := s.Dom&(1<<uint(t.Day())) != 0
	dowOK := s.Dow&(1<<uint(t.Weekday())) != 0
	if s.DomWild && s.DowWild {
		return true
	}
	if s.DomWild {
		return dowOK
	}
	if s.DowWild {
		return domOK
	}
	return domOK || dowOK
}
