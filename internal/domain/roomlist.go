package domain

import "context"

// LocationRoom là một DC/Hall kèm building và site, dùng cho bộ lọc vị trí trên các tab.
type LocationRoom struct {
	ID         int64  `json:"id"`
	Code       string `json:"code"` // mã DC/Hall, duy nhất toàn hệ thống (khớp ServerRow.Room, SwitchRow.Room)
	Kind       string `json:"kind"` // DC | Hall
	BuildingID int64  `json:"buildingId"`
	Building   string `json:"building"`
	SiteID     int64  `json:"siteId"`
	Site       string `json:"site"`
}

// ListLocations trả về mọi DC/Hall, xếp theo site, building, mã.
func ListLocations(ctx context.Context, q Querier) ([]LocationRoom, error) {
	rows, err := q.QueryContext(ctx, `
SELECT rm.id, rm.code, rm.kind, b.id, ` + buildingLabelB + `, s.id, s.name
  FROM rooms rm JOIN buildings b ON b.id = rm.building_id JOIN sites s ON s.id = b.site_id
 ORDER BY s.name, b.name, rm.code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LocationRoom{}
	for rows.Next() {
		var l LocationRoom
		if err := rows.Scan(&l.ID, &l.Code, &l.Kind, &l.BuildingID, &l.Building, &l.SiteID, &l.Site); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
