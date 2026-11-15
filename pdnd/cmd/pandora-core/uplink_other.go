//go:build !windows

package main

import "errors"

// 别的平台还没有宿主用 auto：要绑网卡就传网卡名。
func defaultRoutes() ([]uplinkRoute, error) {
	return nil, errors.New("本平台不支持自动跟随网卡")
}
