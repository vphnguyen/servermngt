package ping

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

// IPResult là kết quả ping một IP.
type IPResult struct {
	Address  string  `json:"address"`
	OK       bool    `json:"ok"`
	Sent     int     `json:"sent"`
	Received int     `json:"received"`
	RTTms    float64 `json:"rttMs"` // trung bình các gói nhận được
	Error    string  `json:"error,omitempty"`
}

// Pinger ping một IP count lần, mỗi gói chờ tối đa timeout.
type Pinger func(ctx context.Context, ip string, count int, timeout time.Duration) IPResult

var seqBase atomic.Uint32

// SystemPinger ping bằng ICMP thuần Go (image distroless không có lệnh ping):
// thử socket ICMP không cần quyền ("udp4", cần sysctl net.ipv4.ping_group_range — Docker bật sẵn),
// không được thì socket raw ("ip4:icmp", cần CAP_NET_RAW). Trên Windows (máy dev) gọi lệnh ping.
func SystemPinger(ctx context.Context, ip string, count int, timeout time.Duration) IPResult {
	if runtime.GOOS == "windows" {
		return windowsPing(ctx, ip, count, timeout)
	}
	return icmpPing(ctx, ip, count, timeout)
}

func icmpPing(ctx context.Context, ip string, count int, timeout time.Duration) IPResult {
	res := IPResult{Address: ip, Sent: count}
	dst := net.ParseIP(ip).To4()
	if dst == nil {
		res.Error = "không phải IPv4"
		return res
	}
	network, conn, err := listen()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer conn.Close()

	var addr net.Addr = &net.IPAddr{IP: dst}
	if network == "udp4" {
		addr = &net.UDPAddr{IP: dst}
	}
	id := os.Getpid() & 0xffff
	var total time.Duration
	buf := make([]byte, 1500)
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			break
		}
		seq := int(seqBase.Add(1) & 0xffff)
		msg := icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: id, Seq: seq, Data: []byte("servermngt")}}
		b, err := msg.Marshal(nil)
		if err != nil {
			res.Error = err.Error()
			return res
		}
		start := time.Now()
		if _, err := conn.WriteTo(b, addr); err != nil {
			res.Error = err.Error()
			continue
		}
		deadline := start.Add(timeout)
		conn.SetReadDeadline(deadline)
		for {
			n, peer, err := conn.ReadFrom(buf)
			if err != nil {
				break // hết giờ chờ gói này
			}
			if !samePeer(peer, dst) {
				continue
			}
			rm, err := icmp.ParseMessage(1, buf[:n])
			if err != nil || rm.Type != ipv4.ICMPTypeEchoReply {
				continue
			}
			echo, ok := rm.Body.(*icmp.Echo)
			// Socket "udp4": kernel tự đặt ID, chỉ so seq.
			if !ok || echo.Seq != seq || (network != "udp4" && echo.ID != id) {
				continue
			}
			res.Received++
			total += time.Since(start)
			break
		}
	}
	res.OK = res.Received > 0
	if res.Received > 0 {
		res.RTTms = float64(total.Microseconds()) / 1000 / float64(res.Received)
		res.Error = ""
	} else if res.Error == "" {
		res.Error = "không trả lời"
	}
	return res
}

func listen() (string, *icmp.PacketConn, error) {
	c, err := icmp.ListenPacket("udp4", "0.0.0.0")
	if err == nil {
		return "udp4", c, nil
	}
	c, err2 := icmp.ListenPacket("ip4:icmp", "0.0.0.0")
	if err2 == nil {
		return "ip4:icmp", c, nil
	}
	return "", nil, fmt.Errorf("không mở được socket ICMP (%v; %v). Cần sysctl net.ipv4.ping_group_range hoặc quyền NET_RAW", err, err2)
}

func samePeer(peer net.Addr, ip net.IP) bool {
	switch a := peer.(type) {
	case *net.UDPAddr:
		return a.IP.Equal(ip)
	case *net.IPAddr:
		return a.IP.Equal(ip)
	}
	return false
}

func windowsPing(ctx context.Context, ip string, count int, timeout time.Duration) IPResult {
	res := IPResult{Address: ip, Sent: count}
	if net.ParseIP(ip).To4() == nil {
		res.Error = "không phải IPv4"
		return res
	}
	out, err := exec.CommandContext(ctx, "ping", "-n", strconv.Itoa(count), "-w", strconv.Itoa(int(timeout.Milliseconds())), ip).Output()
	res.Received = strings.Count(strings.ToUpper(string(out)), "TTL=")
	res.OK = res.Received > 0
	if !res.OK {
		res.Error = "không trả lời"
		var ee *exec.ExitError
		if err != nil && !errors.As(err, &ee) {
			res.Error = err.Error()
		}
	}
	return res
}
