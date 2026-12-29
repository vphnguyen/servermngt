-- Tên VLAN do người dùng đặt (quyết định 2026-12-29): bắt buộc, hiển thị "<số>(<tên>)", ví dụ "204(App-Web)".
-- VLAN đã có được điền tạm "vlan-<số>" để người dùng sửa sau.
ALTER TABLE vlans ADD COLUMN name TEXT NOT NULL DEFAULT '';
UPDATE vlans SET name = 'vlan-' || vlan_no WHERE name = '';
