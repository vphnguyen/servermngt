-- Schema SQLite cho website quản lý Server & IP (theo đặc tả đã duyệt)
PRAGMA foreign_keys = ON;

-- Vị trí: Site → Building → DC/Hall → Rack → Unit
CREATE TABLE sites (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  voltage_v   REAL NOT NULL DEFAULT 230
);
CREATE TABLE buildings (
  id       INTEGER PRIMARY KEY,
  site_id  INTEGER NOT NULL REFERENCES sites(id),
  name     TEXT NOT NULL,
  UNIQUE (site_id, name)
);
CREATE TABLE rooms (                       -- DC hoặc Hall (cùng cấp)
  id           INTEGER PRIMARY KEY,
  building_id  INTEGER NOT NULL REFERENCES buildings(id),
  code         TEXT NOT NULL UNIQUE,       -- ví dụ L03_01
  kind         TEXT NOT NULL CHECK (kind IN ('DC','Hall'))
);
CREATE TABLE racks (
  id              INTEGER PRIMARY KEY,
  room_id         INTEGER NOT NULL REFERENCES rooms(id),
  code            TEXT NOT NULL,           -- ví dụ F12
  u_count         INTEGER NOT NULL DEFAULT 42,
  power_limit_w   REAL NOT NULL DEFAULT 4500,
  UNIQUE (room_id, code)
);

-- Mạng
CREATE TABLE zones (
  id    INTEGER PRIMARY KEY,
  name  TEXT NOT NULL UNIQUE
);
CREATE TABLE switch_clusters (
  id    INTEGER PRIMARY KEY,
  name  TEXT NOT NULL UNIQUE                -- L03, L04, MGMT
);
CREATE TABLE switch_templates (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL UNIQUE,
  ports         INTEGER NOT NULL DEFAULT 48,
  member_count  INTEGER NOT NULL DEFAULT 1,
  u_height      INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE switches (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL UNIQUE,
  name_is_temp  INTEGER NOT NULL DEFAULT 0,
  cluster_id    INTEGER REFERENCES switch_clusters(id),
  template_id   INTEGER NOT NULL REFERENCES switch_templates(id),
  kind          TEXT NOT NULL CHECK (kind IN ('LEAF','Optical pair','Management'))
);
CREATE TABLE switch_members (
  id          INTEGER PRIMARY KEY,
  switch_id   INTEGER NOT NULL REFERENCES switches(id) ON DELETE CASCADE,
  member_no   INTEGER NOT NULL,
  rack_id     INTEGER NOT NULL REFERENCES racks(id),
  u_start     INTEGER NOT NULL,
  u_height    INTEGER NOT NULL DEFAULT 1,
  UNIQUE (switch_id, member_no)
);
CREATE TABLE switch_ports (               -- lỗ cắm: {member}/0/{số}
  id          INTEGER PRIMARY KEY,
  member_id   INTEGER NOT NULL REFERENCES switch_members(id) ON DELETE CASCADE,
  port_no     INTEGER NOT NULL,
  unusable    INTEGER NOT NULL DEFAULT 0, -- trạng thái "không dùng" (chỉ đặt khi lỗ trống)
  unusable_reason TEXT,
  UNIQUE (member_id, port_no)
);

-- Server
CREATE TABLE server_templates (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL UNIQUE,
  u_height      INTEGER NOT NULL,
  psu_count     INTEGER,                    -- NULL = chưa có thông số
  psu_watt      REAL,
  load_factor   REAL                        -- 0.35 = 35%
);
CREATE TABLE server_template_ports (
  id           INTEGER PRIMARY KEY,
  template_id  INTEGER NOT NULL REFERENCES server_templates(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,               -- port0..portN, mgmt
  kind         TEXT NOT NULL CHECK (kind IN ('Data','Mgmt')),
  speed        TEXT NOT NULL,               -- 25G, 10G, 1G...
  UNIQUE (template_id, name)
);
CREATE TABLE servers (
  id               INTEGER PRIMARY KEY,
  serial           TEXT NOT NULL UNIQUE,
  serial_is_temp   INTEGER NOT NULL DEFAULT 0,
  name             TEXT UNIQUE,
  group_name       TEXT,
  note             TEXT,
  template_id      INTEGER NOT NULL REFERENCES server_templates(id),
  rack_id          INTEGER REFERENCES racks(id),   -- NULL khi đã thu hồi
  u_start          INTEGER,
  is_vm_host       INTEGER NOT NULL DEFAULT 0,
  power_cables     INTEGER NOT NULL DEFAULT 0,
  manual_status    TEXT CHECK (manual_status IN ('Đang chạy','Thu hồi')),
  created_at       TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE connections (                 -- một dây: port server → lỗ switch
  id               INTEGER PRIMARY KEY,
  server_id        INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  template_port_id INTEGER NOT NULL REFERENCES server_template_ports(id),
  switch_port_id   INTEGER NOT NULL UNIQUE REFERENCES switch_ports(id),
  UNIQUE (server_id, template_port_id)
);

-- IP
CREATE TABLE ip_ranges (
  id          INTEGER PRIMARY KEY,
  cidr        TEXT NOT NULL UNIQUE,
  parent_id   INTEGER REFERENCES ip_ranges(id),
  vlan_name   TEXT,
  kind        TEXT NOT NULL CHECK (kind IN ('Data','Mgmt')),
  zone_id     INTEGER REFERENCES zones(id),
  link        TEXT NOT NULL CHECK (link IN ('Cluster','Unlinked','Anycast','Parent')),
  cluster_id  INTEGER REFERENCES switch_clusters(id),
  gateway     TEXT,
  status      TEXT CHECK (status IN ('Đang dùng','Dự định','Không còn dùng')),
  purpose     TEXT,
  ticket      TEXT,
  note        TEXT,
  CHECK ((link = 'Cluster') = (cluster_id IS NOT NULL))
);
CREATE TABLE ips (
  id          INTEGER PRIMARY KEY,
  address     TEXT NOT NULL UNIQUE,
  range_id    INTEGER NOT NULL REFERENCES ip_ranges(id),
  server_id   INTEGER NOT NULL REFERENCES servers(id),
  warning     TEXT                          -- cờ cảnh báo (ví dụ sau khi rút dây)
);

-- Người dùng & lịch sử
CREATE TABLE users (
  id             INTEGER PRIMARY KEY,
  username       TEXT NOT NULL UNIQUE,
  password_hash  TEXT NOT NULL,             -- bcrypt/argon2
  role           TEXT NOT NULL CHECK (role IN ('Xem','Vận hành','Quản trị'))
);
CREATE TABLE history (
  id           INTEGER PRIMARY KEY,
  at           TEXT NOT NULL DEFAULT (datetime('now')),
  user_id      INTEGER REFERENCES users(id),
  actor        TEXT NOT NULL,
  object_type  TEXT NOT NULL,
  object_id    INTEGER,
  action       TEXT NOT NULL,
  old_value    TEXT,
  new_value    TEXT
);
CREATE TABLE pending_issues (              -- danh sách "cần xử lý" sau import
  id       INTEGER PRIMARY KEY,
  kind     TEXT NOT NULL,
  target   TEXT NOT NULL,
  detail   TEXT NOT NULL,
  todo     TEXT
);

CREATE INDEX idx_servers_rack ON servers(rack_id);
CREATE INDEX idx_ips_server ON ips(server_id);
CREATE INDEX idx_ips_range ON ips(range_id);
CREATE INDEX idx_conn_server ON connections(server_id);
CREATE INDEX idx_history_obj ON history(object_type, object_id);
