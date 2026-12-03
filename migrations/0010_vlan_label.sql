-- Nhãn VLAN tự đặt. Nhãn tự suy ra: VLAN Public → "Public", thuộc zone DMZ → "DMZ" (subnet Anycast không VLAN → "Anycast").
-- VLAN thuộc zone không phải DMZ thì dùng nhãn tự đặt (có thể trống).
ALTER TABLE vlans ADD COLUMN label TEXT;
