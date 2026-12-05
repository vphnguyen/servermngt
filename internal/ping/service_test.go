package ping_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/dbtest"
	"github.com/vphnguyen/servermngt/internal/ping"
)

func TestConfigValidateAndSave(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	cfg, err := ping.LoadConfig(ctx, d.R)
	if err != nil || cfg != ping.DefaultConfig() {
		t.Fatalf("mặc định: %+v %v", cfg, err)
	}
	var rule *ping.RuleError
	for _, bad := range []ping.Config{
		{IntervalSec: 5, Count: 2, TimeoutMs: 1000},
		{IntervalSec: 60, Count: 0, TimeoutMs: 1000},
		{IntervalSec: 60, Count: 11, TimeoutMs: 1000},
		{IntervalSec: 60, Count: 2, TimeoutMs: 50},
	} {
		if err := ping.SaveConfig(ctx, d, audit.Actor{Name: "qt"}, bad); !errors.As(err, &rule) {
			t.Fatalf("%+v phải bị chặn, được %v", bad, err)
		}
	}
	want := ping.Config{Enabled: true, IntervalSec: 30, Count: 3, TimeoutMs: 500}
	if err := ping.SaveConfig(ctx, d, audit.Actor{Name: "qt"}, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := ping.LoadConfig(ctx, d.R); got != want {
		t.Fatalf("đọc lại %+v", got)
	}
	var n int
	d.R.QueryRow(`SELECT count(*) FROM history WHERE object_type = 'settings'`).Scan(&n)
	if n != 1 {
		t.Fatalf("phải ghi 1 dòng lịch sử, được %d", n)
	}
}

// Ping mọi IP data của server đang lắp; server OK khi ít nhất một IP trả lời.
func TestRunPingsDataIPs(t *testing.T) {
	d := dbtest.New(t)
	dbtest.Seed(t, d)
	ctx := context.Background()
	var mu sync.Mutex
	var got []string
	gotCount := 0
	s := &ping.Service{DB: d, Pinger: func(_ context.Context, ip string, count int, _ time.Duration) ping.IPResult {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, ip)
		gotCount = count
		return ping.IPResult{Address: ip, Sent: count, Received: map[bool]int{true: count}[ip == "10.0.0.11"], OK: ip == "10.0.0.11"}
	}}
	s.Run(ctx, ping.Config{Enabled: true, IntervalSec: 60, Count: 3, TimeoutMs: 500})
	st, err := s.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if gotCount != 3 || len(got) != 2 {
		t.Fatalf("phải ping 2 IP data với -c 3, được %v -c %d", got, gotCount)
	}
	r, ok := st.Servers[1]
	if !ok || !r.OK || len(r.IPs) != 2 || st.Total != 1 || st.Up != 1 {
		t.Fatalf("server 1 phải OK (1 trong 2 IP trả lời): %+v", st)
	}
	if st.Running || st.LastEnd == nil {
		t.Fatalf("lượt ping phải kết thúc: %+v", st)
	}
}
