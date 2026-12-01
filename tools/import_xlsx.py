"""Nạp file Excel đã chuẩn hóa (đã duyệt) vào SQLite theo schema.sql."""
import sqlite3, sys, re, ipaddress
import openpyxl

XLSX, SCHEMA, DB = sys.argv[1], sys.argv[2], sys.argv[3]
wb = openpyxl.load_workbook(XLSX, data_only=True)

def rows(name):
    ws = wb[name]
    it = ws.iter_rows(values_only=True)
    head = next(it)
    for r in it:
        if r[0] is None: continue
        yield dict(zip(head, r))

con = sqlite3.connect(DB)
con.execute("PRAGMA foreign_keys = ON")
con.executescript(open(SCHEMA, encoding="utf-8").read())
cur = con.cursor()
def ins(sql, *a):
    cur.execute(sql, a); return cur.lastrowid

# Vị trí (site/building chưa biết → tạm)
site = ins("INSERT INTO sites(name) VALUES (?)", "Chưa rõ (site)")
bld = ins("INSERT INTO buildings(site_id,name) VALUES (?,?)", site, "Chưa rõ (building)")
room = ins("INSERT INTO rooms(building_id,code,kind) VALUES (?,?,?)", bld, "L03_01", "DC")
racks = {}
def rack(code):
    if code not in racks: racks[code] = ins("INSERT INTO racks(room_id,code) VALUES (?,?)", room, code)
    return racks[code]

# Switch
clusters = {}
def cluster(n):
    if n not in clusters: clusters[n] = ins("INSERT INTO switch_clusters(name) VALUES (?)", n)
    return clusters[n]
stpl = {}
port_id = {}  # (switch name, hole) -> switch_port id
for s in rows("Switch"):
    t = s["Template"]
    if t not in stpl:
        stpl[t] = ins("INSERT INTO switch_templates(name,ports,u_height) VALUES (?,?,?)", t, s["Số lỗ"], s["Số U"])
    sid = ins("INSERT INTO switches(name,name_is_temp,cluster_id,template_id,kind) VALUES (?,?,?,?,?)",
              s["Tên"], 1 if s["Tên tạm?"] == "Có" else 0, cluster(s["Cụm"]), stpl[t], s["Loại"])
    mid = ins("INSERT INTO switch_members(switch_id,member_no,rack_id,u_start,u_height) VALUES (?,?,?,?,?)",
              sid, 0, rack(s["Rack"]), s["U bắt đầu"], s["Số U"])
    for p in range(s["Số lỗ"]):
        port_id[(s["Tên"], f"0/0/{p}")] = ins("INSERT INTO switch_ports(member_id,port_no) VALUES (?,?)", mid, p)

# Template server
tpl, tport = {}, {}
for t in rows("Template"):
    if not str(t["Tên (tạm)"]).strip() or t["Port data"] is None: continue
    tid = ins("INSERT INTO server_templates(name,u_height,psu_count,psu_watt,load_factor) VALUES (?,?,?,?,?)",
              t["Tên (tạm)"], t["Số U"], t["Số PSU"], t["Công suất PSU (W)"], t["Hệ số tải"])
    tpl[t["Tên (tạm)"]] = tid
    for i in range(t["Port data"]):
        tport[(tid, f"port{i}")] = ins("INSERT INTO server_template_ports(template_id,name,kind,speed) VALUES (?,?,?,?)",
                                      tid, f"port{i}", "Data", t["Tốc độ port"])
    tport[(tid, "mgmt")] = ins("INSERT INTO server_template_ports(template_id,name,kind,speed) VALUES (?,?,?,?)",
                               tid, "mgmt", "Mgmt", "1G")

# Server
srv = {}
for s in rows("Server"):
    sid = ins("""INSERT INTO servers(serial,serial_is_temp,name,group_name,note,template_id,rack_id,u_start)
                 VALUES (?,?,?,?,?,?,?,?)""",
              s["Serial"], 1 if s["Serial tạm?"] == "Có" else 0, s["Tên"], s["Nhóm"], s["Ghi chú"],
              tpl[s["Template"]], rack(s["Rack"]), s["U bắt đầu"])
    srv[s["Serial"]] = (sid, tpl[s["Template"]])

# Đấu nối
for c in rows("Đấu nối"):
    sid, tid = srv[c["Serial server"]]
    ins("INSERT INTO connections(server_id,template_port_id,switch_port_id) VALUES (?,?,?)",
        sid, tport[(tid, c["Port server"])], port_id[(c["Switch"], c["Lỗ cắm"])])

# Zone & range
zones = {}
def zone(n):
    if not n: return None
    if n not in zones: zones[n] = ins("INSERT INTO zones(name) VALUES (?)", n)
    return zones[n]
LINK = {"Dải mẹ": "Parent", "Chưa gắn switch": "Unlinked", "Anycast – không gắn switch": "Anycast"}
rng = {}; parents = []
for r in rows("Range"):
    g = r["Gắn với"]
    link = LINK.get(g, "Cluster")
    cl = cluster(g.replace("Cụm ", "")) if link == "Cluster" else None
    rid = ins("""INSERT INTO ip_ranges(cidr,vlan_name,kind,zone_id,link,cluster_id,gateway,status,purpose,ticket,note)
                 VALUES (?,?,?,?,?,?,?,?,?,?,?)""",
              r["CIDR"], r["Tên VLAN"], r["Loại"], zone(r["Zone"]), link, cl, r["Gateway (giữ chỗ)"],
              r["Trạng thái"] or None, r["Mục đích"], r["Ticket"], r["Ghi chú"])
    rng[r["CIDR"]] = rid
    if r["Dải mẹ"]: parents.append((rid, r["Dải mẹ"]))
for rid, p in parents:
    if p in rng: cur.execute("UPDATE ip_ranges SET parent_id=? WHERE id=?", (rng[p], rid))

# IP
for i in rows("IP"):
    ins("INSERT INTO ips(address,range_id,server_id) VALUES (?,?,?)", i["IP"], rng[i["Range"]], srv[i["Serial server"]][0])

# Cần xử lý + lịch sử
for x in rows("Cần xử lý"):
    ins("INSERT INTO pending_issues(kind,target,detail,todo) VALUES (?,?,?,?)", x["Loại"], x["Đối tượng"], x["Chi tiết"], x["Cần làm"])
ins("INSERT INTO history(actor,object_type,action,new_value) VALUES (?,?,?,?)",
    "import", "system", "Import từ Excel", "ServerMNGT_chuan_hoa.xlsx (đã duyệt)")
con.commit()
con.close()
