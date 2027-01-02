// Package insight contains the client-side measurement and routing policy.
// It operates only on a sanitized profile, never on the subscription source.
package insight

import (
	"errors"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const DefaultTarget = "http://cp.cloudflare.com/generate_204"

func Target(raw string) string {
	if raw == "" {
		return DefaultTarget
	}
	return raw
}

// Custom probes support plain host names and HTTP(S) paths without credentials.
func URL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 1024 || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("请输入 HTTP 或 HTTPS 地址，不含账号、查询参数或片段")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New("端口应在 1 至 65535 之间")
		}
	}
	return u.String(), nil
}

type Reading struct {
	MS    int   `json:"ms"`
	At    int64 `json:"at"`
	Round int64 `json:"round"`
}

func Add(history []Reading, ms int, round int64) []Reading {
	return append([]Reading{{ms, time.Now().UnixMilli(), round}}, history[:min(len(history), 9)]...)
}

type Rule struct {
	Domain   string `json:"domain"`
	Suffix   bool   `json:"suffix"`
	Target   string `json:"target"`
	Disabled bool   `json:"disabled"`
}

func (r Rule) Line() string {
	kind := "DOMAIN"
	if r.Suffix {
		kind = "DOMAIN-SUFFIX"
	}
	return kind + "," + r.Domain + "," + r.Target
}

type Overrides struct {
	Rules []Rule `json:"rules,omitempty"`
	Final string `json:"final,omitempty"`
	DNS   string `json:"dns,omitempty"`
}

func Domain(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	_, ipErr := netip.ParseAddr(name)
	if len(name) > 253 || ipErr == nil {
		return "", errors.New("请输入域名，不含协议、端口或 IP")
	}
	for l := range strings.SplitSeq(name, ".") {
		if len(l) == 0 || len(l) > 63 || strings.HasPrefix(l, "-") || strings.HasSuffix(l, "-") || strings.Trim(l, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return "", errors.New("请输入有效域名，国际化域名请使用 Punycode")
		}
	}
	return name, nil
}

// Put replaces the same match, or puts a new one first. Rules are stored
// in priority order. Index -1 indicates a new rule.
func (o Overrides) Put(index int, rule Rule) (Overrides, error) {
	var err error
	rule.Domain, err = Domain(rule.Domain)
	if err != nil {
		return o, err
	}
	if index < -1 || index >= len(o.Rules) {
		return o, errors.New("规则已更改，请重试")
	}
	o.Rules = slices.Clone(o.Rules)
	for i, r := range o.Rules {
		if r.Domain == rule.Domain && r.Suffix == rule.Suffix && i != index {
			if index >= 0 {
				return o, errors.New("已有相同的匹配规则")
			}
			index = i
		}
	}
	if index < 0 {
		o.Rules = append([]Rule{rule}, o.Rules...)
	} else {
		o.Rules[index] = rule
	}
	return o, nil
}

func (o Overrides) Apply(out map[string]any, groups []string) error {
	if len(o.Rules) > 256 {
		return errors.New("每份订阅最多支持 256 条自定义规则")
	}
	valid := func(s string) bool {
		return s != "" && !strings.ContainsAny(s, ",\r\n") && strings.TrimSpace(s) == s && (s == "DIRECT" || s == "REJECT" || slices.Contains(groups, s))
	}
	if o.DNS != "" {
		if o.DNS != "1.1.1.1" && o.DNS != "8.8.8.8" && o.DNS != "223.5.5.5" {
			return errors.New("不支持此 DNS 服务")
		}
		dns, _ := out["dns"].(map[string]any)
		if dns == nil {
			dns = map[string]any{}
		}
		dns["enable"] = true
		dns["nameserver"] = []string{"https://" + o.DNS + "/dns-query"}
		out["dns"] = dns
	}
	var rules []any
	for _, r := range o.Rules {
		if r.Disabled {
			continue
		}
		d, err := Domain(r.Domain)
		if err != nil || d != r.Domain {
			return errors.New("自定义规则域名无效")
		}
		if !valid(r.Target) {
			return errors.New("自定义规则的目标无效，请检查策略组或禁用该规则")
		}
		rules = append(rules, r.Line())
	}
	if o.Final != "" && !valid(o.Final) {
		return errors.New("默认出口无效，请检查策略组")
	}
	if len(rules) == 0 && o.Final == "" {
		return nil
	}
	var base []any
	switch raw := out["rules"].(type) {
	case []any:
		base = raw
	case []string:
		for _, r := range raw {
			base = append(base, r)
		}
	}
	for _, r := range base {
		if line, ok := r.(string); ok && o.Final != "" {
			kind, _, _ := strings.Cut(line, ",")
			switch strings.ToUpper(strings.TrimSpace(kind)) {
			case "MATCH", "FINAL":
				continue
			}
		}
		rules = append(rules, r)
	}
	if o.Final != "" {
		rules = append(rules, "MATCH,"+o.Final)
	}
	out["rules"] = rules
	return nil
}
