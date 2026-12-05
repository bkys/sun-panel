package mijia

import (
	"encoding/json"
	"strconv"
	"strings"
)

// SpecOption value-list 里的一个可选值。
type SpecOption struct {
	Value int    `json:"value"`
	Label string `json:"label"`
}

// SpecProperty 展平后的 MIoT 属性。
type SpecProperty struct {
	Siid        int          `json:"siid"`
	Piid        int          `json:"piid"`
	Name        string       `json:"name"`
	Desc        string       `json:"desc"`
	ServiceName string       `json:"serviceName"`
	ServiceDesc string       `json:"serviceDesc"`
	Format      string       `json:"format"`
	Unit        string       `json:"unit"`
	Readable    bool         `json:"readable"`
	Writable    bool         `json:"writable"`
	Min         float64      `json:"min"`
	Max         float64      `json:"max"`
	Step        float64      `json:"step"`
	HasRange    bool         `json:"hasRange"`
	Options     []SpecOption `json:"options"`
	Kind        string       `json:"kind"` // toggle / slider / choice / value
}

// SpecAction MIoT 动作。
type SpecAction struct {
	Siid        int    `json:"siid"`
	Aiid        int    `json:"aiid"`
	Name        string `json:"name"`
	Desc        string `json:"desc"`
	ServiceDesc string `json:"serviceDesc"`
	InputCount  int    `json:"inputCount"`
}

// DeviceSpec 一台设备（按 spec_type 共享）的完整规格。
type DeviceSpec struct {
	Services   []string       `json:"services"`
	Properties []SpecProperty `json:"properties"`
	Actions    []SpecAction   `json:"actions"`
	Valid      bool           `json:"valid"`
}

// 内部配置服务不是日常控制项，整段跳过。
var internalServices = map[string]bool{
	"device-information": true,
	"scene":              true,
	"misc":               true,
	"switch-ext":         true,
	"default":            true,
}

type rawSpec struct {
	Services []rawService `json:"services"`
}

type rawService struct {
	IID         int           `json:"iid"`
	Type        string        `json:"type"`
	Description string        `json:"description"`
	Comment     string        `json:"comment"`
	Properties  []rawProperty `json:"properties"`
	Actions     []rawAction   `json:"actions"`
}

type rawProperty struct {
	IID         int             `json:"iid"`
	Type        string          `json:"type"`
	Description string          `json:"description"`
	Comment     string          `json:"comment"`
	Format      string          `json:"format"`
	Unit        string          `json:"unit"`
	Access      json.RawMessage `json:"access"`
	ValueRange  json.RawMessage `json:"value-range"`
	ValueList   []rawValueItem  `json:"value-list"`
}

type rawValueItem struct {
	Value       int    `json:"value"`
	Description string `json:"description"`
	Comment     string `json:"comment"`
}

type rawAction struct {
	IID         int             `json:"iid"`
	Type        string          `json:"type"`
	Description string          `json:"description"`
	Comment     string          `json:"comment"`
	In          json.RawMessage `json:"in"`
}

// ParseSpec 解析 getspec / 公开规格站的 services 数组。
func ParseSpec(raw json.RawMessage) *DeviceSpec {
	spec := &DeviceSpec{
		Services:   []string{},
		Properties: []SpecProperty{},
		Actions:    []SpecAction{},
	}
	if len(raw) == 0 {
		return spec
	}

	var root rawSpec
	if err := json.Unmarshal(raw, &root); err != nil {
		return spec
	}

	for _, svc := range root.Services {
		parts := strings.Split(svc.Type, ":")
		if len(parts) < 5 || parts[0] != "urn" || parts[2] != "service" {
			continue
		}
		serviceName := parts[3]
		spec.Services = append(spec.Services, serviceName)
		if internalServices[serviceName] || svc.IID <= 0 {
			continue
		}

		serviceDesc := firstNonEmpty(svc.Comment, svc.Description, serviceName)

		for _, p := range svc.Properties {
			if prop := parseProperty(p, svc.IID, serviceName, serviceDesc); prop != nil {
				spec.Properties = append(spec.Properties, *prop)
			}
		}
		for _, a := range svc.Actions {
			if action := parseAction(a, svc.IID, serviceDesc); action != nil {
				spec.Actions = append(spec.Actions, *action)
			}
		}
	}

	spec.Valid = len(spec.Properties) > 0 || len(spec.Actions) > 0
	return spec
}

func parseProperty(p rawProperty, siid int, serviceName, serviceDesc string) *SpecProperty {
	parts := strings.Split(p.Type, ":")
	if len(parts) < 5 || parts[2] != "property" || p.IID <= 0 {
		return nil
	}
	name := parts[3]

	readable, writable := parseAccess(p.Access)

	min, max, step, hasRange := parseRange(p.ValueRange)

	options := make([]SpecOption, 0, len(p.ValueList))
	for _, item := range p.ValueList {
		label := firstNonEmpty(item.Comment, item.Description)
		if label == "" {
			label = strconv.Itoa(item.Value)
		}
		options = append(options, SpecOption{Value: item.Value, Label: label})
	}

	kind := "value"
	format := p.Format
	switch {
	case format == "bool":
		kind = "toggle"
	case isNumericFormat(format) && len(options) > 0:
		kind = "choice"
	case isNumericFormat(format) && hasRange:
		kind = "slider"
	}

	return &SpecProperty{
		Siid:        siid,
		Piid:        p.IID,
		Name:        name,
		Desc:        firstNonEmpty(p.Comment, p.Description, name),
		ServiceName: serviceName,
		ServiceDesc: serviceDesc,
		Format:      format,
		Unit:        normalizeUnit(p.Unit, name),
		Readable:    readable,
		Writable:    writable,
		Min:         min,
		Max:         max,
		Step:        step,
		HasRange:    hasRange,
		Options:     options,
		Kind:        kind,
	}
}

func parseAction(a rawAction, siid int, serviceDesc string) *SpecAction {
	parts := strings.Split(a.Type, ":")
	if len(parts) < 5 || parts[2] != "action" || a.IID <= 0 {
		return nil
	}
	inputCount := 0
	trimmed := strings.TrimSpace(string(a.In))
	if strings.HasPrefix(trimmed, "[") {
		var arr []json.RawMessage
		if json.Unmarshal(a.In, &arr) == nil {
			inputCount = len(arr)
		}
	}
	return &SpecAction{
		Siid:        siid,
		Aiid:        a.IID,
		Name:        parts[3],
		Desc:        firstNonEmpty(a.Comment, a.Description, parts[3]),
		ServiceDesc: serviceDesc,
		InputCount:  inputCount,
	}
}

func parseAccess(raw json.RawMessage) (readable, writable bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return true, false
	}
	var arr []string
	if strings.HasPrefix(trimmed, "[") && json.Unmarshal(raw, &arr) == nil {
		if len(arr) == 0 {
			return true, false
		}
		for _, a := range arr {
			switch a {
			case "read":
				readable = true
			case "write":
				writable = true
			}
		}
		return readable, writable
	}
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single == "read", single == "write"
	}
	return true, false
}

func parseRange(raw json.RawMessage) (min, max, step float64, ok bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, 0, 1, false
	}
	if strings.HasPrefix(trimmed, "[") {
		var arr []float64
		if json.Unmarshal(raw, &arr) == nil && len(arr) >= 2 {
			step = 1
			if len(arr) >= 3 && arr[2] > 0 {
				step = arr[2]
			}
			return arr[0], arr[1], step, true
		}
		return 0, 0, 1, false
	}
	var obj struct {
		Min  float64 `json:"min"`
		Max  float64 `json:"max"`
		Step float64 `json:"step"`
	}
	if json.Unmarshal(raw, &obj) == nil && (obj.Max != 0 || obj.Min != 0) {
		if obj.Step <= 0 {
			obj.Step = 1
		}
		return obj.Min, obj.Max, obj.Step, true
	}
	return 0, 0, 1, false
}

func isNumericFormat(format string) bool {
	switch format {
	case "int", "uint8", "uint16", "uint32", "int8", "int16", "int32", "int64", "uint64", "float", "double":
		return true
	}
	return false
}

func normalizeUnit(unit, name string) string {
	u := strings.TrimSpace(unit)
	switch strings.ToLower(u) {
	case "", "none", "null", "n/a", "-":
		return guessUnit(name)
	case "percentage":
		return "%"
	case "celsius":
		return "℃"
	case "kelvin":
		return "K"
	}
	return u
}

func guessUnit(name string) string {
	switch name {
	case "temperature":
		return "℃"
	case "relative-humidity", "humidity", "brightness":
		return "%"
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
