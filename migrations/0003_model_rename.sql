-- migrate:no-foreign-keys
-- 1. Đổi khái niệm "template" thành "model" trong DB.
-- 2. Bỏ cột servers.name; tên cũ (nếu có) chuyển vào ghi chú để không mất dữ liệu.
-- Chạy với foreign_keys=OFF (dựng lại bảng servers); khóa ngoại được kiểm tra trước khi commit.

ALTER TABLE server_templates RENAME TO server_models;
ALTER TABLE server_template_ports RENAME TO server_model_ports;
ALTER TABLE server_model_ports RENAME COLUMN template_id TO model_id;
ALTER TABLE switch_templates RENAME TO switch_models;
ALTER TABLE switches RENAME COLUMN template_id TO model_id;
ALTER TABLE connections RENAME COLUMN template_port_id TO model_port_id;

-- SQLite không DROP COLUMN được với cột UNIQUE → dựng lại bảng servers.
CREATE TABLE servers_new (
  id               INTEGER PRIMARY KEY,
  serial           TEXT NOT NULL UNIQUE,
  serial_is_temp   INTEGER NOT NULL DEFAULT 0,
  group_name       TEXT,
  note             TEXT,
  model_id         INTEGER NOT NULL REFERENCES server_models(id),
  rack_id          INTEGER REFERENCES racks(id),   -- NULL khi đã thu hồi
  u_start          INTEGER,
  is_vm_host       INTEGER NOT NULL DEFAULT 0,
  power_cables     INTEGER NOT NULL DEFAULT 0,
  manual_status    TEXT CHECK (manual_status IN ('Đang chạy','Thu hồi')),
  created_at       TEXT NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO servers_new (id, serial, serial_is_temp, group_name, note, model_id, rack_id, u_start,
                         is_vm_host, power_cables, manual_status, created_at)
SELECT id, serial, serial_is_temp, group_name,
       CASE
         WHEN name IS NULL OR name = '' THEN note
         WHEN note IS NULL OR note = '' THEN 'Tên: ' || name
         ELSE 'Tên: ' || name || char(10) || note
       END,
       template_id, rack_id, u_start, is_vm_host, power_cables, manual_status, created_at
  FROM servers;

DROP TABLE servers;
ALTER TABLE servers_new RENAME TO servers;
CREATE INDEX idx_servers_rack ON servers(rack_id);
