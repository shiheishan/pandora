// Package clientinput 只导入明确支持的单节点，不解释规则、DNS 或第三方完整配置。
package clientinput

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/aegispanel/nodeagent/internal/jsoncheck"
	"github.com/aegispanel/nodeagent/outbound"
	"gopkg.in/yaml.v2"
)

// Node 是不含本地监听/认证的中立远端节点；宿主分配本地资源后组装 config v1。
type Node struct {
	Name     string             `json:"name"`
	Type     string             `json:"type"`
	Settings outbound.HY3Config `json:"settings"`
}

// Decode 导入 pandora 节点扩展 v1，不代表对应第三方原生内核支持 HY3。
func Decode(format string, r io.Reader) (Node, error) {
	b, err := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if err != nil || len(b) > 1<<20 {
		return Node{}, errors.New("节点输入读取失败或超过 1 MiB")
	}
	var n Node
	switch format {
	case "mihomo", "clash-meta":
		n, err = decodeMihomo(b)
	case "sing-box":
		n, err = decodeSingbox(b)
	case "xray":
		n, err = decodeXray(b)
	default:
		return Node{}, errors.New("节点格式不支持")
	}
	if err != nil {
		return Node{}, err
	}
	if n.Name == "" || len(n.Name) > 256 || n.Type != "hy3" {
		return Node{}, errors.New("节点名称或协议不合法")
	}
	encoded, err := json.Marshal(n.Settings)
	if err != nil {
		return Node{}, errors.New("节点参数无法编码")
	}
	var settings map[string]any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&settings); err != nil {
		return Node{}, errors.New("节点参数无法解析")
	}
	if err := outbound.ValidateHY3Settings(settings); err != nil {
		return Node{}, err
	}
	return n, nil
}

func strictJSON(b []byte, value any) error {
	if jsoncheck.Object(b) != nil {
		return errors.New("节点 JSON 结构不合法")
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(value) != nil {
		return errors.New("节点字段或类型不支持")
	}
	return nil
}

func strictYAML(b []byte, value any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.SetStrict(true)
	var raw any
	if decoder.Decode(&raw) != nil {
		return errors.New("节点 YAML 重复键或结构不合法")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("只接受单个 YAML 节点")
	}
	// yaml.v2 直接解到整数会截断小数；转为保留标量类型的 JSON 再严格解码。
	normalized, err := yamlJSON(raw, 0)
	if err != nil {
		return err
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return errors.New("节点 YAML 标量不支持")
	}
	return strictJSON(data, value)
}

func yamlJSON(value any, depth int) (any, error) {
	if depth > 32 {
		return nil, errors.New("节点 YAML 嵌套过深")
	}
	switch v := value.(type) {
	case map[any]any:
		result := make(map[string]any, len(v))
		for k, item := range v {
			key, ok := k.(string)
			if !ok {
				return nil, errors.New("节点 YAML 键必须为字符串")
			}
			converted, err := yamlJSON(item, depth+1)
			if err != nil {
				return nil, err
			}
			result[key] = converted
		}
		return result, nil
	case []any:
		result := make([]any, len(v))
		for i, item := range v {
			converted, err := yamlJSON(item, depth+1)
			if err != nil {
				return nil, err
			}
			result[i] = converted
		}
		return result, nil
	default:
		return value, nil
	}
}

// extensions 是 pandora v1 的显式私有扩展，不冒充第三方官方协议字段。
type extensions struct {
	Mode              string `json:"mode,omitempty" yaml:"mode,omitempty"`
	Caps              string `json:"caps,omitempty" yaml:"caps,omitempty"`
	FECGroup          int    `json:"fec_group,omitempty" yaml:"fec_group,omitempty"`
	Obfs              string `json:"obfs,omitempty" yaml:"obfs,omitempty"`
	ObfsPassword      string `json:"obfs_password,omitempty" yaml:"obfs_password,omitempty"`
	TCPFallback       bool   `json:"tcp_fallback,omitempty" yaml:"tcp_fallback,omitempty"`
	CertificateSHA256 string `json:"certificate_sha256,omitempty" yaml:"certificate_sha256,omitempty"`
}

func (e extensions) apply(c *outbound.HY3Config) {
	c.Mode, c.Caps, c.FECGroup = e.Mode, e.Caps, e.FECGroup
	c.Obfs, c.ObfsPassword, c.TCPFallback = e.Obfs, e.ObfsPassword, e.TCPFallback
	c.CertificateSHA256 = e.CertificateSHA256
}
