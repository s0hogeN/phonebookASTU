package main

import (
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const (
	browserCookie    = "phonebook_login"
	browserThreshold = 3
	ipThreshold      = 12
	ipWindow         = time.Hour
	lockDuration     = time.Hour
	maxLoginKeys     = 100000
)

// Прокси должен сам перезаписывать X-Real-IP. По умолчанию заголовки не используются.
func (app *application) loginIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	peer = peer.Unmap()
	if peer == app.trustedProxy {
		if addr, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil && addr.Zone() == "" {
			return addr.Unmap().String()
		}
	}
	return peer.String()
}

type loginRecord struct {
	fails   []time.Time
	locked  bool
	expires time.Time
}

type loginLimiter struct {
	mu          sync.Mutex
	records     map[string]*loginRecord
	nextCleanup time.Time
	clock       func() time.Time
}

type loginResult struct {
	remaining int
	retry     time.Duration
	full      bool
}

func (l *loginLimiter) record(key string, now time.Time) *loginRecord {
	if rec := l.records[key]; rec != nil {
		if now.Before(rec.expires) {
			return rec
		}
		delete(l.records, key)
	}
	return nil
}

// Проверка пароля и учёт результата выполняются за одну критическую секцию.
// Внутри нет чтения HTTP-запроса, сетевых операций или обращения к БД.
func (l *loginLimiter) check(browser, ip string, verify func() bool) loginResult {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.clock != nil {
		now = l.clock()
	}
	if l.records == nil {
		l.records = make(map[string]*loginRecord)
	}
	if !now.Before(l.nextCleanup) {
		for k, r := range l.records {
			if !now.Before(r.expires) {
				delete(l.records, k)
			}
		}
		l.nextCleanup = now.Add(time.Minute)
	}
	browser = "browser:" + browser
	ip = "ip:" + ip
	b, p := l.record(browser, now), l.record(ip, now)
	var wait time.Duration
	for _, rec := range []*loginRecord{b, p} {
		if rec != nil && rec.locked {
			wait = max(wait, rec.expires.Sub(now))
		}
	}
	if wait > 0 || verify == nil {
		return loginResult{retry: wait}
	}
	// Не вытесняем активные блокировки, даже если достигнут лимит памяти.
	if len(l.records) >= maxLoginKeys-1 && (b == nil || p == nil) {
		return loginResult{full: true}
	}
	if verify() {
		delete(l.records, browser)
		return loginResult{}
	}
	if b == nil {
		b = &loginRecord{}
		l.records[browser] = b
	}
	if p == nil {
		p = &loginRecord{}
		l.records[ip] = p
	}
	b.fails = append(b.fails, now)
	b.expires = now.Add(sessionTTL)
	// Скользящий час для всего IP, в том числе при смене браузера.
	for len(p.fails) > 0 && !p.fails[0].After(now.Add(-ipWindow)) {
		p.fails = p.fails[1:]
	}
	p.fails = append(p.fails, now)
	p.expires = now.Add(ipWindow)
	if len(b.fails) >= browserThreshold {
		b.locked = true
		b.expires = now.Add(lockDuration)
	}
	if len(p.fails) >= ipThreshold {
		p.locked = true
		p.expires = now.Add(lockDuration)
	}
	if b.locked || p.locked {
		return loginResult{retry: lockDuration}
	}
	return loginResult{remaining: min(browserThreshold-len(b.fails), ipThreshold-len(p.fails))}
}
