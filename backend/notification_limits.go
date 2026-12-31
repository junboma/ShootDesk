package main

import (
	"fmt"
	"sync"
	"time"
)

// A shared admission gate covers queued and settings-page sends. Conservatively
// spacing all Feishu recipients also covers secret rotation for the same bot.
// No network, sleep, or database transaction runs under this lock.
type notificationLimits struct {
	mu   sync.Mutex
	next time.Time
}

type notificationDeferred time.Duration

func (d notificationDeferred) Error() string {
	return fmt.Sprintf("机器人发送频率受限，请在 %d 秒后重试", d.seconds())
}
func (d notificationDeferred) seconds() int64 {
	return max(1, int64((time.Duration(d)+time.Second-1)/time.Second))
}

func (l *notificationLimits) admit(now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Before(l.next) {
		return notificationDeferred(l.next.Sub(now))
	}
	// At most two sends in any second and 99 sends in any minute.
	l.next = now.Add(610 * time.Millisecond)
	return nil
}
