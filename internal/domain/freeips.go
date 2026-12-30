package domain

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// IPStatuses: trạng thái của một IP (kiểu phpIPAM). IP gán cho server mặc định "Used".
var IPStatuses = []string{"Used", "Reserved", "DHCP", "Offline"}

// IPSave: thông tin một IP nhập trên web. Address chỉ dùng khi thêm.
// Thêm IP không gắn server: miễn quy tắc 1; được ở range gắn cụm switch hoặc Anycast.
type IPSave struct {
	Address  string `json:"address"`
	Status   string `json:"status"`
	MAC      string `json:"mac"`
	Owner    string `json:"owner"`
	Hostname string `json:"hostname"`
	Note     string `json:"note"`
}

var (
	hostnameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,62})(\.[A-Za-z0-9]([A-Za-z0-9-]{0,62}))*$`)
	macHexRe   = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// NormalizeMAC nhận aa:bb:cc:dd:ee:ff, aa-bb-..., aabb.ccdd.eeff hoặc 12 ký tự hex; trả về dạng aa:bb:cc:dd:ee:ff.
func NormalizeMAC(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	h := strings.NewReplacer(":", "", "-", "", ".", "").Replace(strings.ToLower(s))
	if !macHexRe.MatchString(h) {
		return "", false
	}
	parts := make([]string, 6)
	for i := range parts {
		parts[i] = h[i*2 : i*2+2]
	}
	return strings.Join(parts, ":"), true
}

func (s *IPSave) normalize(serverIP bool) error {
	s.Status = strings.TrimSpace(s.Status)
	if s.Status == "" {
		s.Status = "Reserved"
		if serverIP {
			s.Status = "Used"
		}
	}
	if !slices.Contains(IPStatuses, s.Status) {
		return ruleErr("Trạng thái IP phải là một trong: %s", strings.Join(IPStatuses, ", "))
	}
	mac, ok := NormalizeMAC(s.MAC)
	if !ok {
		return ruleErr("MAC không hợp lệ: %q (ví dụ aa:bb:cc:dd:ee:ff)", strings.TrimSpace(s.MAC))
	}
	s.MAC = mac
	s.Hostname = strings.TrimSpace(s.Hostname)
	if s.Hostname != "" && (len(s.Hostname) > 253 || !hostnameRe.MatchString(s.Hostname)) {
		return ruleErr("Hostname không hợp lệ: %q (chỉ chữ, số, dấu '-' và '.')", s.Hostname)
	}
	s.Owner = strings.TrimSpace(s.Owner)
	s.Note = strings.TrimSpace(s.Note)
	if len([]rune(s.Owner)) > 200 {
		return ruleErr("Người phụ trách tối đa 200 ký tự")
	}
	if len([]rune(s.Note)) > 500 {
		return ruleErr("Ghi chú tối đa 500 ký tự")
	}
	return nil
}

// hostnameTaken: hostname duy nhất toàn hệ thống, không phân biệt hoa thường.
func hostnameTaken(ctx context.Context, tx *sql.Tx, hostname string, exceptID int64) error {
	if hostname == "" {
		return nil
	}
	var addr string
	err := tx.QueryRowContext(ctx, `SELECT address FROM ips WHERE lower(hostname) = lower(?) AND id <> ?`, hostname, exceptID).Scan(&addr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return ruleErr("Hostname %s đã dùng cho IP %s", hostname, addr)
}

func (s IPSave) auditMap() map[string]any {
	m := map[string]any{"trạng thái": s.Status}
	for k, v := range map[string]string{"MAC": s.MAC, "người phụ trách": s.Owner, "hostname": s.Hostname, "ghi chú": s.Note} {
		if v != "" {
			m[k] = v
		}
	}
	return m
}

// addrHolder mô tả ai đang giữ một địa chỉ (cho thông báo lỗi).
func addrHolder(ctx context.Context, q Querier, addr string) string {
	rows, err := q.QueryContext(ctx, `
SELECT coalesce('cho server ' || s.serial, '(không gắn server, trạng thái ' || i.status || ')')
  FROM ips i LEFT JOIN servers s ON s.id = i.server_id WHERE i.address = ?`, addr)
	if err != nil {
		return "?"
	}
	defer rows.Close()
	var who string
	if rows.Next() {
		_ = rows.Scan(&who)
	}
	return who
}

// CreateIP thêm một IP không gắn server vào range (Vận hành).
// Quy tắc: range gắn cụm switch hoặc Anycast, chưa "Không còn dùng"; địa chỉ trong range,
// không phải network/gateway/broadcast, chưa cấp; hostname không trùng.
func CreateIP(ctx context.Context, d *db.DB, actor audit.Actor, rangeID int64, s IPSave) (id int64, err error) {
	err = inTx(ctx, d, func(tx *sql.Tx) error { id, err = createIP(ctx, tx, actor, rangeID, s); return err })
	return id, err
}

func createIP(ctx context.Context, tx *sql.Tx, actor audit.Actor, rangeID int64, s IPSave) (int64, error) {
	if err := s.normalize(false); err != nil {
		return 0, err
	}
	var cidr, link string
	var gateway, status sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT cidr, gateway, link, status FROM ip_ranges WHERE id = ?`, rangeID).
		Scan(&cidr, &gateway, &link, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if link != "Cluster" && link != "Anycast" {
		return 0, ruleErr("Subnet %s là subnet %s, không thêm IP được. Chỉ subnet gắn cụm switch hoặc Anycast mới có IP", cidr, linkLabel[link])
	}
	if status.String == "Không còn dùng" {
		return 0, ruleErr("Subnet %s đã \"Không còn dùng\", không thêm IP", cidr)
	}
	r, err := ParseRange(cidr, gateway.String)
	if err != nil {
		return 0, ruleErr("Subnet %s lỗi dữ liệu: %v", cidr, err)
	}
	r.Anycast = link == "Anycast"
	a, ok := ParseIPv4(s.Address)
	if !ok {
		return 0, ruleErr("Địa chỉ IP không hợp lệ: %q", strings.TrimSpace(s.Address))
	}
	if !r.Contains(a) {
		return 0, ruleErr("%s không thuộc subnet %s", a, cidr)
	}
	if r.Reserved(a) {
		return 0, ruleErr("%s là địa chỉ giữ chỗ (network, gateway hoặc broadcast)", a)
	}
	if n, err := queryInt(ctx, tx, `SELECT count(*) FROM ips WHERE address = ?`, a.String()); err != nil {
		return 0, err
	} else if n > 0 {
		return 0, ruleErr("%s đã được cấp %s", a, addrHolder(ctx, tx, a.String()))
	}
	if err := hostnameTaken(ctx, tx, s.Hostname, 0); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO ips(address, range_id, server_id, status, mac, owner, hostname, note) VALUES (?, ?, NULL, ?, ?, ?, ?, ?)`,
		a.String(), rangeID, s.Status, nullStr(s.MAC), nullStr(s.Owner), nullStr(s.Hostname), nullStr(s.Note))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	newV := s.auditMap()
	newV["IP"] = a.String()
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "range", ObjectID: &rangeID, Action: "Thêm IP", New: newV}); err != nil {
		return 0, err
	}
	return id, nil
}

type ipRec struct {
	address  string
	rangeID  int64
	serverID sql.NullInt64
	cur      IPSave
}

func loadIP(ctx context.Context, tx *sql.Tx, id int64) (ipRec, error) {
	var r ipRec
	var mac, owner, host, note sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT address, range_id, server_id, status, mac, owner, hostname, note FROM ips WHERE id = ?`, id).
		Scan(&r.address, &r.rangeID, &r.serverID, &r.cur.Status, &mac, &owner, &host, &note)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	r.cur.MAC, r.cur.Owner, r.cur.Hostname, r.cur.Note = mac.String, owner.String, host.String, note.String
	return r, err
}

// UpdateIP sửa trạng thái, MAC, người phụ trách, hostname, ghi chú của một IP (có hoặc không gắn server).
// Địa chỉ không đổi được: muốn đổi thì xóa rồi thêm lại.
func UpdateIP(ctx context.Context, d *db.DB, actor audit.Actor, id int64, s IPSave) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return updateIP(ctx, tx, actor, id, s) })
}

func updateIP(ctx context.Context, tx *sql.Tx, actor audit.Actor, id int64, s IPSave) error {
	rec, err := loadIP(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.normalize(rec.serverID.Valid); err != nil {
		return err
	}
	s.Address = ""
	if s == rec.cur {
		return nil
	}
	if err := hostnameTaken(ctx, tx, s.Hostname, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE ips SET status = ?, mac = ?, owner = ?, hostname = ?, note = ? WHERE id = ?`,
		s.Status, nullStr(s.MAC), nullStr(s.Owner), nullStr(s.Hostname), nullStr(s.Note), id); err != nil {
		return err
	}
	oldV, newV := rec.cur.auditMap(), s.auditMap()
	oldV["IP"], newV["IP"] = rec.address, rec.address
	objType, objID := "range", rec.rangeID
	if rec.serverID.Valid {
		objType, objID = "server", rec.serverID.Int64
	}
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: objType, ObjectID: &objID, Action: "Sửa IP", Old: oldV, New: newV}); err != nil {
		return err
	}
	return nil
}

// DeleteIP xóa một IP không gắn server. IP của server gỡ ở trang server (ReleaseIP).
func DeleteIP(ctx context.Context, d *db.DB, actor audit.Actor, id int64) error {
	tx, err := d.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rec, err := loadIP(ctx, tx, id)
	if err != nil {
		return err
	}
	if rec.serverID.Valid {
		return ruleErr("IP %s đang gán cho server: gỡ IP ở trang server", rec.address)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ips WHERE id = ?`, id); err != nil {
		return err
	}
	oldV := rec.cur.auditMap()
	oldV["IP"] = rec.address
	if err := audit.Record(ctx, tx, audit.Entry{Actor: actor, ObjectType: "range", ObjectID: &rec.rangeID, Action: "Xóa IP", Old: oldV}); err != nil {
		return err
	}
	return tx.Commit()
}
