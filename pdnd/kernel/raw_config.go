package kernel

import (
	"fmt"
	"github.com/aegispanel/nodeagent/internal/confnum"
	"strings"
)

func rawValue(raw map[string]any, key string) any {
	if value, ok := raw[key]; ok {
		return value
	}
	camel := strings.ReplaceAll(key, "_", "")
	for candidate, value := range raw {
		if strings.EqualFold(strings.ReplaceAll(candidate, "_", ""), camel) {
			return value
		}
	}
	return nil
}

func rawString(raw map[string]any, key string) string {
	value, _ := rawValue(raw, key).(string)
	return strings.TrimSpace(value)
}

// rawInt 读一个整数字段，数值形态的归一见 confnum。
func rawInt(value any) (int, bool) {
	return confnum.Int(value)
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func stringList(v any) ([]string, error) {
	switch value := v.(type) {
	case string:
		if strings.TrimSpace(value) == "" {
			return nil, nil
		}
		return []string{value}, nil
	case []string:
		return append([]string(nil), value...), nil
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return nil, fmt.Errorf("列表包含非字符串或空值")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		if v == nil {
			return nil, nil
		}
		return nil, fmt.Errorf("必须是字符串或字符串列表")
	}
}

// isMKCPNetwork 判断配置里的 network 是不是 mKCP。
//
// 认三种写法：面板里存的是 "mkcp"，而客户端配置文件（v2rayN 之类）
// 导出的是 "kcp"，用户直接把那段贴过来是常事。
func isMKCPNetwork(network string) bool {
	switch strings.ToLower(strings.TrimSpace(network)) {
	case "mkcp", "kcp", "m-kcp":
		return true
	}
	return false
}
