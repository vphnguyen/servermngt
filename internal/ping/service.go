package ping

import (
	"context"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/vphnguyen/servermngt/internal/db"
)

// ServerResult là trạng thái mạng của một server: OK khi ít nhất một IP data trả lời.
type ServerResult struct {
	OK  bool       `json:"ok"`
	At  time.Time  `json:"at"`
	IPs []IPResult `json:"ips"`
}

// Status là trạng thái module ping cho giao diện.
type Status struct {
	Config    Config                 `json:"config"`
	Running   bool                   `json:"running"`
	LastStart *time.Time             `json:"lastStart"`
	LastEnd   *time.Time             `json:"lastEnd"`
	Total     int                    `json:"total"` // số server có IP data ở lượt gần nhất
	Up        int                    `json:"up"`
	Error     string                 `json:"error,omitempty"`
	Servers   map[int64]ServerResult `json:"servers"`
}

// Service chạy ping định kỳ. Kết quả chỉ nằm trong bộ nhớ (1 replica); khởi động lại thì chờ lượt mới.
type Service struct {
	DB     *db.DB
	Log    *slog.Logger
	Pinger Pinger // nil = SystemPinger
	Now    func() time.Time

	mu        sync.Mutex
	running   bool
	lastStart *time.Time
	lastEnd   *time.Time
	lastErr   string
	results   map[int64]ServerResult
}

const workers = 32

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

// RunScheduler kiểm tra mỗi 5 giây, tới chu kỳ thì chạy một lượt ping. Dừng khi ctx bị hủy.
func (s *Service) RunScheduler(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		s.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) tick(ctx context.Context) {
	release := s.DB.Hold()
	cfg, err := LoadConfig(ctx, s.DB.R)
	release()
	if err != nil || !cfg.Enabled {
		return
	}
	s.mu.Lock()
	due := !s.running && (s.lastStart == nil || s.now().Sub(*s.lastStart) >= time.Duration(cfg.IntervalSec)*time.Second)
	s.mu.Unlock()
	if due {
		s.Run(ctx, cfg)
	}
}

// RunNow chạy một lượt ngay (nút "Ping ngay"), không chờ xong. false = đang có lượt chạy.
func (s *Service) RunNow(ctx context.Context) (bool, error) {
	release := s.DB.Hold()
	cfg, err := LoadConfig(ctx, s.DB.R)
	release()
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	busy := s.running
	s.mu.Unlock()
	if busy {
		return false, nil
	}
	go s.Run(context.WithoutCancel(ctx), cfg)
	return true, nil
}

type target struct {
	serverID int64
	address  string
}

// Run ping mọi IP data của server đang lắp (không tính server thu hồi), song song tối đa 32 IP.
func (s *Service) Run(ctx context.Context, cfg Config) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	start := s.now()
	s.lastStart = &start
	s.mu.Unlock()

	targets, err := s.targets(ctx)
	results := map[int64]ServerResult{}
	if err == nil {
		results = s.pingAll(ctx, cfg, targets)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = false
	end := s.now()
	s.lastEnd = &end
	if err != nil {
		s.lastErr = err.Error()
		s.log().Error("ping: đọc danh sách IP", "err", err)
		return
	}
	s.lastErr = commonError(results)
	s.results = results
}

func (s *Service) targets(ctx context.Context) ([]target, error) {
	release := s.DB.Hold()
	defer release()
	rows, err := s.DB.R.QueryContext(ctx, `
SELECT i.server_id, i.address
  FROM ips i
  JOIN ip_ranges r ON r.id = i.range_id
  JOIN servers s ON s.id = i.server_id
 WHERE r.kind = 'Data' AND s.rack_id IS NOT NULL AND coalesce(s.manual_status, '') <> 'Thu hồi'
 ORDER BY i.server_id, i.address`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.serverID, &t.address); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) pingAll(ctx context.Context, cfg Config, targets []target) map[int64]ServerResult {
	pinger := s.Pinger
	if pinger == nil {
		pinger = SystemPinger
	}
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	res := make([]IPResult, len(targets))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				res[i] = pinger(ctx, targets[i].address, cfg.Count, timeout)
			}
		}()
	}
	for i := range targets {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	at := s.now()
	out := map[int64]ServerResult{}
	for i, t := range targets {
		r := out[t.serverID]
		r.At = at
		r.IPs = append(r.IPs, res[i])
		r.OK = r.OK || res[i].OK
		out[t.serverID] = r
	}
	return out
}

// commonError: mọi IP đều lỗi cùng một lý do không phải "không trả lời" (VD không mở được socket) → báo ở màn Settings.
func commonError(results map[int64]ServerResult) string {
	msg := ""
	for _, r := range results {
		for _, ip := range r.IPs {
			if ip.OK || ip.Error == "" || ip.Error == "không trả lời" {
				return ""
			}
			if msg == "" {
				msg = ip.Error
			} else if msg != ip.Error {
				return ""
			}
		}
	}
	return msg
}

// Status trả về trạng thái hiện tại (bản sao).
func (s *Service) Status(ctx context.Context) (Status, error) {
	release := s.DB.Hold()
	cfg, err := LoadConfig(ctx, s.DB.R)
	release()
	if err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{Config: cfg, Running: s.running, LastStart: s.lastStart, LastEnd: s.lastEnd, Error: s.lastErr,
		Servers: make(map[int64]ServerResult, len(s.results))}
	ids := make([]int64, 0, len(s.results))
	for id := range s.results {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	for _, id := range ids {
		r := s.results[id]
		st.Servers[id] = r
		st.Total++
		if r.OK {
			st.Up++
		}
	}
	return st, nil
}
