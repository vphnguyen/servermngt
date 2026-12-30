package domain

import (
	"context"
	"net/netip"
	"sort"
)

// RangeRow là một range trong màn Range/VLAN. Giao diện tự dựng cây theo ParentID.
type RangeRow struct {
	ID         int64   `json:"id"`
	CIDR       string  `json:"cidr"`
	ParentID   *int64  `json:"parentId"`
	VLAN       *string `json:"vlan"` // tên hiển thị VLAN (xem vlanLabelSQL)
	VLANID     *int64  `json:"vlanId"`
	VLANNo     *int    `json:"vlanNo"`
	VLANPublic bool    `json:"vlanPublic"`
	Kind       string  `json:"kind"` // Data | Mgmt
	Zone       *string `json:"zone"`
	ZoneDMZ    bool    `json:"zoneDmz"` // zone được đánh dấu DMZ
	Link       string  `json:"link"`    // Cluster | Unlinked | Anycast | Parent
	Cluster    *string `json:"cluster"`
	Gateway    *string `json:"gateway"`
	Status     *string `json:"status"`
	Purpose    *string `json:"purpose"`
	Ticket     *string `json:"ticket"` // mã ticket
	Note       *string `json:"note"`
	CreatedOn  *string `json:"createdOn"` // ngày tạo YYYY-MM-DD, sửa được

	Size     int `json:"size"`     // tổng số địa chỉ của CIDR
	Usable   int `json:"usable"`   // số địa chỉ cấp được (trừ network/gateway/broadcast)
	Used     int `json:"used"`     // số IP đã cấp trong range
	Warnings int `json:"warnings"` // số IP bị gắn cờ cảnh báo

	// Chỉ có ý nghĩa với range có range con: phần đã chia và phần còn trống để chia tiếp.
	Allocated int      `json:"allocated"` // số địa chỉ đã chia cho range con
	Free      []string `json:"free"`      // các khối CIDR còn trống, tăng dần

	Assignable bool `json:"assignable"` // cấp IP được (gắn cụm switch, không phải "Không còn dùng")
}

const rangesSQL = `
SELECT r.id, r.cidr, r.parent_id, ` + vlanLabelSQL + `, v.id, v.vlan_no, coalesce(v.is_public, 0), r.kind, z.name, r.link, cl.name,
       r.gateway, r.status, r.purpose, r.ticket, r.note,
       (SELECT count(*) FROM ips i WHERE i.range_id = r.id),
       (SELECT count(*) FROM ips i WHERE i.range_id = r.id AND i.warning IS NOT NULL),
       coalesce(z.is_dmz, 0), r.created_on
  FROM ip_ranges r
  LEFT JOIN zones z ON z.id = r.zone_id` + vlanJoinSQL + `
  LEFT JOIN switch_clusters cl ON cl.id = r.cluster_id`

// ListRanges trả về mọi range, xếp theo địa chỉ, kèm số IP đã dùng và
// (với range mẹ) các khối còn trống để chia tiếp.
func ListRanges(ctx context.Context, q Querier) ([]RangeRow, error) {
	rows, err := q.QueryContext(ctx, rangesSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []RangeRow{}
	for rows.Next() {
		var r RangeRow
		if err := rows.Scan(&r.ID, &r.CIDR, &r.ParentID, &r.VLAN, &r.VLANID, &r.VLANNo, &r.VLANPublic, &r.Kind, &r.Zone, &r.Link, &r.Cluster,
			&r.Gateway, &r.Status, &r.Purpose, &r.Ticket, &r.Note, &r.Used, &r.Warnings,
			&r.ZoneDMZ, &r.CreatedOn); err != nil {
			return nil, err
		}
		r.Free = []string{}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	prefixes := make(map[int64]netip.Prefix, len(out))
	for i := range out {
		r := &out[i]
		gw := ""
		if r.Gateway != nil {
			gw = *r.Gateway
		}
		pr, err := ParseRange(r.CIDR, gw)
		if err != nil {
			// CIDR/gateway lỗi từ dữ liệu cũ: vẫn hiện, không tính số liệu.
			continue
		}
		pr.Anycast = r.Link == "Anycast"
		prefixes[r.ID] = pr.Prefix
		r.Size = int(pr.size())
		r.Usable = pr.UsableCount()
		r.Assignable = r.Link == "Cluster" && (r.Status == nil || *r.Status != "Không còn dùng")
	}

	children := map[int64][]netip.Prefix{}
	for _, r := range out {
		if r.ParentID == nil {
			continue
		}
		if p, ok := prefixes[r.ID]; ok {
			children[*r.ParentID] = append(children[*r.ParentID], p)
		}
	}
	for i := range out {
		r := &out[i]
		p, ok := prefixes[r.ID]
		kids := children[r.ID]
		if !ok || (len(kids) == 0 && r.Link != "Parent") {
			continue
		}
		free := FreeBlocks(p, kids)
		freeN := 0
		for _, f := range free {
			r.Free = append(r.Free, f.String())
			freeN += 1 << (32 - f.Bits())
		}
		r.Allocated = r.Size - freeN
	}

	sort.SliceStable(out, func(a, b int) bool {
		pa, okA := prefixes[out[a].ID]
		pb, okB := prefixes[out[b].ID]
		if okA != okB {
			return okA
		}
		if !okA {
			return out[a].CIDR < out[b].CIDR
		}
		if pa.Addr() != pb.Addr() {
			return pa.Addr().Less(pb.Addr())
		}
		return pa.Bits() < pb.Bits() // range lớn trước range con cùng địa chỉ đầu
	})
	return out, nil
}

// FreeBlocks trả về các khối CIDR lớn nhất trong parent chưa bị range con nào chiếm,
// xếp tăng dần. Range con nằm ngoài parent bị bỏ qua.
func FreeBlocks(parent netip.Prefix, children []netip.Prefix) []netip.Prefix {
	parent = parent.Masked()
	var kids []netip.Prefix
	for _, c := range children {
		c = c.Masked()
		if c.Addr().Is4() && parent.Overlaps(c) {
			kids = append(kids, c)
		}
	}
	var out []netip.Prefix
	var walk func(b netip.Prefix)
	walk = func(b netip.Prefix) {
		overlap := false
		for _, c := range kids {
			if c.Bits() <= b.Bits() && c.Contains(b.Addr()) {
				return // khối này nằm trọn trong một range con
			}
			if b.Overlaps(c) {
				overlap = true
			}
		}
		if !overlap {
			out = append(out, b)
			return
		}
		if b.Bits() >= 32 {
			return
		}
		lo := netip.PrefixFrom(b.Addr(), b.Bits()+1)
		hiAddr := fromU32(toU32(b.Addr()) | 1<<(31-b.Bits()))
		walk(lo)
		walk(netip.PrefixFrom(hiAddr, b.Bits()+1))
	}
	walk(parent)
	return out
}
