-- Bỏ "Vai trò" của switch (LEAF / Optical pair / Management): phân loại switch dùng loại của model switch
-- (switch_models.port_type, migration 0017). Cột chỉ có CHECK của chính nó nên DROP COLUMN được.
ALTER TABLE switches DROP COLUMN kind;
