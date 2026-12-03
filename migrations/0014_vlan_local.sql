-- migrate:no-foreign-keys
-- VLAN thêm loại "Local" (mạng nội bộ): như Public, không thuộc zone. Một VLAN là đúng một trong:
-- Public, Local, hoặc thuộc một zone. SQLite không sửa CHECK bằng ALTER được → dựng lại bảng vlans.

CREATE TABLE vlans_new (
  id         INTEGER PRIMARY KEY,
  vlan_no    INTEGER NOT NULL UNIQUE CHECK (vlan_no BETWEEN 1 AND 4094),
  is_public  INTEGER NOT NULL DEFAULT 0,
  is_local   INTEGER NOT NULL DEFAULT 0,
  zone_id    INTEGER REFERENCES zones(id),
  note       TEXT,
  label      TEXT,
  CHECK (is_public + is_local <= 1),
  CHECK ((is_public + is_local = 1) = (zone_id IS NULL))
);

INSERT INTO vlans_new (id, vlan_no, is_public, is_local, zone_id, note, label)
SELECT id, vlan_no, is_public, 0, zone_id, note, label FROM vlans;

DROP TABLE vlans;
ALTER TABLE vlans_new RENAME TO vlans;
