/**
 * Switch được phép chọn khi cắm dây cho một port server:
 * - cùng tòa nhà với server (switch chưa có vị trí thì không hiện);
 * - cùng loại port (quang, đồng…, không phân biệt hoa thường) nếu port đã khai báo loại.
 * Port chưa khai báo loại → không lọc theo loại.
 */
export function switchesForPort(switches, port, buildingId) {
  const type = port.portType?.toLowerCase() ?? '';
  return switches.filter(
    (s) => s.buildingId != null && s.buildingId === buildingId && (!type || s.portType?.toLowerCase() === type),
  );
}
