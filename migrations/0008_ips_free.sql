-- migrate:no-foreign-keys
-- IP không gắn server (kiểu phpIPAM): server_id được NULL, thêm trạng thái, MAC, người phụ trách,
-- hostname (duy nhất, không phân biệt hoa thường), ghi chú.
-- SQLite không bỏ NOT NULL bằng ALTER được → dựng lại bảng ips.

CREATE TABLE ips_new (
  id          INTEGER PRIMARY KEY,
  address     TEXT NOT NULL UNIQUE,
  range_id    INTEGER NOT NULL REFERENCES ip_ranges(id),
  server_id   INTEGER REFERENCES servers(id),   -- NULL: IP không gắn server
  status      TEXT NOT NULL DEFAULT 'Used' CHECK (status IN ('Used','Reserved','DHCP','Offline')),
  mac         TEXT,                             -- dạng aa:bb:cc:dd:ee:ff
  owner       TEXT,
  hostname    TEXT,
  note        TEXT,
  warning     TEXT                              -- cờ cảnh báo (ví dụ sau khi rút dây)
);

INSERT INTO ips_new (id, address, range_id, server_id, warning)
SELECT id, address, range_id, server_id, warning FROM ips;

DROP TABLE ips;
ALTER TABLE ips_new RENAME TO ips;

CREATE INDEX idx_ips_server ON ips(server_id);
CREATE INDEX idx_ips_range ON ips(range_id);
CREATE UNIQUE INDEX idx_ips_hostname ON ips(lower(hostname)) WHERE hostname IS NOT NULL;
