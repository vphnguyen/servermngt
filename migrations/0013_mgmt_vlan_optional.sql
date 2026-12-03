-- Subnet MGMT không bắt buộc VLAN / zone (quyết định 2026-12-04): đóng các mục "cần chuẩn hóa" về VLAN
-- của subnet MGMT chưa có VLAN (sinh ra từ migration 0007).
UPDATE pending_issues
   SET resolved_at = datetime('now'), resolved_by = 'Hệ thống (MGMT không bắt buộc VLAN)'
 WHERE kind = 'VLAN' AND resolved_at IS NULL
   AND target IN (SELECT cidr FROM ip_ranges WHERE kind = 'Mgmt' AND vlan_id IS NULL);
