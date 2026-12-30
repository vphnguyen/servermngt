package domain

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/vphnguyen/servermngt/internal/audit"
	"github.com/vphnguyen/servermngt/internal/db"
)

// serverForWrite là thông tin server cần khi kiểm tra quy tắc trước khi ghi.
type serverForWrite struct {
	ID      int64
	Serial  string
	ModelID int64
	Retired bool
}

func loadServerForWrite(ctx context.Context, tx *sql.Tx, id int64) (serverForWrite, error) {
	var s serverForWrite
	var rack sql.NullInt64
	var manual sql.NullString
	err := tx.QueryRowContext(ctx,
		`SELECT id, serial, model_id, rack_id, manual_status FROM servers WHERE id = ?`, id).
		Scan(&s.ID, &s.Serial, &s.ModelID, &rack, &manual)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	s.Retired = !rack.Valid || manual.String == "Thu hồi"
	return s, err
}

// connectedClusters trả về các cụm switch mà server đang cắm vào (id → tên).
func connectedClusters(ctx context.Context, q Querier, serverID int64) (map[int64]string, error) {
	rows, err := q.QueryContext(ctx, `
SELECT DISTINCT cl.id, cl.name
  FROM connections c
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
  JOIN switch_clusters cl ON cl.id = sw.cluster_id
 WHERE c.server_id = ?`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// syncIPWarnings đặt/gỡ cờ cảnh báo trên IP của server sau khi đấu nối thay đổi (quy tắc 4).
// IP vẫn được giữ lại; chỉ gắn cờ khi server không còn cắm vào switch nào thuộc cụm
// mà range của IP gắn vào (tức IP không còn thỏa quy tắc 1). Cắm lại đúng cụm thì gỡ cờ.
func syncIPWarnings(ctx context.Context, tx *sql.Tx, serverID int64) (warned, cleared []string, err error) {
	clusters, err := connectedClusters(ctx, tx, serverID)
	if err != nil {
		return nil, nil, err
	}
	type ipState struct {
		id        int64
		address   string
		link      string
		clusterID sql.NullInt64
		cluster   sql.NullString
		warning   sql.NullString
	}
	rows, err := tx.QueryContext(ctx, `
SELECT i.id, i.address, r.link, r.cluster_id, cl.name, i.warning
  FROM ips i
  JOIN ip_ranges r ON r.id = i.range_id
  LEFT JOIN switch_clusters cl ON cl.id = r.cluster_id
 WHERE i.server_id = ?`, serverID)
	if err != nil {
		return nil, nil, err
	}
	var ips []ipState
	for rows.Next() {
		var s ipState
		if err := rows.Scan(&s.id, &s.address, &s.link, &s.clusterID, &s.cluster, &s.warning); err != nil {
			rows.Close()
			return nil, nil, err
		}
		ips = append(ips, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	for _, ip := range ips {
		_, plugged := clusters[ip.clusterID.Int64]
		valid := ip.link == "Cluster" && ip.clusterID.Valid && plugged
		switch {
		case !valid && !ip.warning.Valid:
			msg := fmt.Sprintf("Server không còn cắm vào switch thuộc cụm %s", ip.cluster.String)
			if _, err := tx.ExecContext(ctx, `UPDATE ips SET warning = ? WHERE id = ?`, msg, ip.id); err != nil {
				return nil, nil, err
			}
			warned = append(warned, ip.address)
		case valid && ip.warning.Valid:
			if _, err := tx.ExecContext(ctx, `UPDATE ips SET warning = NULL WHERE id = ?`, ip.id); err != nil {
				return nil, nil, err
			}
			cleared = append(cleared, ip.address)
		}
	}
	return warned, cleared, nil
}

// ConnectRequest: cắm port của server vào một port switch.
type ConnectRequest struct {
	ModelPortID  int64 `json:"modelPortId"`
	SwitchPortID int64 `json:"switchPortId"`
}

// Connect cắm một dây. Chặn: server đã thu hồi, port không thuộc model,
// port server đã có dây, port switch "không dùng" hoặc đã có dây (quy tắc 10).
func Connect(ctx context.Context, d *db.DB, actor audit.Actor, serverID int64, req ConnectRequest) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return connect(ctx, tx, actor, serverID, req) })
}

func connect(ctx context.Context, tx *sql.Tx, actor audit.Actor, serverID int64, req ConnectRequest) error {
	srv, err := loadServerForWrite(ctx, tx, serverID)
	if err != nil {
		return err
	}
	if srv.Retired {
		return ruleErr("Server đã thu hồi, không cắm dây được")
	}

	var portName, speed string
	err = tx.QueryRowContext(ctx,
		`SELECT name, speed FROM server_model_ports WHERE id = ? AND model_id = ?`,
		req.ModelPortID, srv.ModelID).Scan(&portName, &speed)
	if errors.Is(err, sql.ErrNoRows) {
		return ruleErr("Port không thuộc model của server")
	}
	if err != nil {
		return err
	}

	var current string
	err = tx.QueryRowContext(ctx, `
SELECT sw.name FROM connections c
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
 WHERE c.server_id = ? AND c.model_port_id = ?`, serverID, req.ModelPortID).Scan(&current)
	if err == nil {
		return ruleErr("%s đã cắm vào %s, hãy rút dây trước", portName, current)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var (
		unusable       bool
		member, portNo int
		switchName     string
		occSerial      sql.NullString
	)
	err = tx.QueryRowContext(ctx, `
SELECT p.unusable, m.member_no, p.port_no, sw.name, s.serial
  FROM switch_ports p
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
  LEFT JOIN connections c ON c.switch_port_id = p.id
  LEFT JOIN servers s ON s.id = c.server_id
 WHERE p.id = ?`, req.SwitchPortID).Scan(&unusable, &member, &portNo, &switchName, &occSerial)
	if errors.Is(err, sql.ErrNoRows) {
		return ruleErr("Port switch không tồn tại")
	}
	if err != nil {
		return err
	}
	display := DisplayPort(member, portNo, speed)
	if unusable {
		return ruleErr("Port %s của %s đang đặt \"Không dùng\"", display, switchName)
	}
	if occSerial.Valid {
		return ruleErr("Port %s của %s đã có dây của server %s", display, switchName, occSerial.String)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO connections(server_id, model_port_id, switch_port_id) VALUES (?, ?, ?)`,
		serverID, req.ModelPortID, req.SwitchPortID); err != nil {
		return err
	}
	_, cleared, err := syncIPWarnings(ctx, tx, serverID)
	if err != nil {
		return err
	}

	label, err := cableLabel(ctx, tx, serverID, req.ModelPortID)
	if err != nil {
		return err
	}
	newV := map[string]any{"dây": label}
	if len(cleared) > 0 {
		newV["IP hết cảnh báo"] = cleared
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server", ObjectID: &serverID,
		Action: "Cắm dây", New: newV,
	}); err != nil {
		return err
	}
	return nil
}

// Disconnect rút dây khỏi một port của server. IP được giữ lại và gắn cờ
// cảnh báo nếu không còn thỏa quy tắc 1 (quy tắc 4).
func Disconnect(ctx context.Context, d *db.DB, actor audit.Actor, serverID, modelPortID int64) error {
	return inTx(ctx, d, func(tx *sql.Tx) error { return disconnect(ctx, tx, actor, serverID, modelPortID) })
}

func disconnect(ctx context.Context, tx *sql.Tx, actor audit.Actor, serverID, modelPortID int64) error {
	if _, err := loadServerForWrite(ctx, tx, serverID); err != nil {
		return err
	}

	var (
		connID          int64
		portName, speed string
		switchName      string
		member, portNo  int
	)
	err := tx.QueryRowContext(ctx, `
SELECT c.id, tp.name, tp.speed, sw.name, m.member_no, p.port_no
  FROM connections c
  JOIN server_model_ports tp ON tp.id = c.model_port_id
  JOIN switch_ports p ON p.id = c.switch_port_id
  JOIN switch_members m ON m.id = p.member_id
  JOIN switches sw ON sw.id = m.switch_id
 WHERE c.server_id = ? AND c.model_port_id = ?`, serverID, modelPortID).
		Scan(&connID, &portName, &speed, &switchName, &member, &portNo)
	if errors.Is(err, sql.ErrNoRows) {
		return ruleErr("Port này chưa cắm dây")
	}
	if err != nil {
		return err
	}

	label, err := cableLabel(ctx, tx, serverID, modelPortID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE id = ?`, connID); err != nil {
		return err
	}
	warned, _, err := syncIPWarnings(ctx, tx, serverID)
	if err != nil {
		return err
	}

	var newV any
	if len(warned) > 0 {
		newV = map[string]any{"IP bị cảnh báo": warned}
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		Actor: actor, ObjectType: "server", ObjectID: &serverID,
		Action: "Rút dây",
		Old:    map[string]any{"dây": label},
		New:    newV,
	}); err != nil {
		return err
	}
	return nil
}
