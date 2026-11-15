//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// defaultRoutes 读 IPv4 路由表里的整段默认路由，带上网卡状态、类型与跃点合计。
// 读不到某块网卡的详情就跳过那条（网卡可能正在消失）。
func defaultRoutes() ([]uplinkRoute, error) {
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_INET, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	var out []uplinkRoute
	for _, row := range table.Rows() {
		if row.DestinationPrefix.PrefixLength != 0 {
			continue
		}
		ifRow := windows.MibIfRow2{InterfaceIndex: row.InterfaceIndex}
		if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &ifRow) != nil {
			continue
		}
		ipRow := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceLuid: row.InterfaceLuid}
		if windows.GetIpInterfaceEntry(&ipRow) != nil {
			continue
		}
		out = append(out, uplinkRoute{
			index:  int(row.InterfaceIndex),
			metric: row.Metric + ipRow.Metric,
			up:     ifRow.OperStatus == windows.IfOperStatusUp,
			ifType: ifRow.Type,
			text:   windows.UTF16ToString(ifRow.Alias[:]) + " " + windows.UTF16ToString(ifRow.Description[:]),
		})
	}
	return out, nil
}
