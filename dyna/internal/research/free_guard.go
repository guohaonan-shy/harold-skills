package research

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// IsFreeInspect reports whether a POST /v1/inspect JSON response confirms that an endpoint is free.
// It fails closed: missing, ambiguous, or non-zero price without a "free" tag returns false.
func IsFreeInspect(raw []byte) (bool, string) {
	var info struct {
		Tags  []string        `json:"tags"`
		Price json.RawMessage `json:"price"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return false, fmt.Sprintf("无法解析端点详情（fail-closed）：%v", err)
	}
	for _, tag := range info.Tags {
		if strings.EqualFold(strings.TrimSpace(tag), "free") {
			return true, ""
		}
	}
	ok, reason := isZeroPrice(info.Price)
	if ok {
		return true, ""
	}
	if reason == "" {
		reason = "未发现 free 标签且无法确认价格为 $0"
	}
	return false, reason
}

func isZeroPrice(raw json.RawMessage) (bool, string) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return false, "端点缺少 price 与 free 标签（fail-closed）"
	}

	var num float64
	if err := json.Unmarshal(trimmed, &num); err == nil {
		if num == 0 {
			return true, ""
		}
		return false, fmt.Sprintf("端点价格为 $%g（非免费）", num)
	}

	var str string
	if err := json.Unmarshal(trimmed, &str); err == nil {
		s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(str), "$"))
		if strings.EqualFold(s, "free") {
			return true, ""
		}
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			if v == 0 {
				return true, ""
			}
			return false, fmt.Sprintf("端点价格为 %s（非免费）", str)
		}
		return false, fmt.Sprintf("无法确认价格 %q 是否免费（fail-closed）", str)
	}

	var obj struct {
		Type   string   `json:"type"`
		Value  *float64 `json:"value"`
		Amount *struct {
			Value *float64 `json:"value"`
		} `json:"amount"`
		FlatFee *struct {
			Value *float64 `json:"value"`
		} `json:"flatFee"`
	}
	if err := json.Unmarshal(trimmed, &obj); err == nil {
		if strings.EqualFold(strings.TrimSpace(obj.Type), "free") {
			return true, ""
		}
		if obj.FlatFee != nil && obj.FlatFee.Value != nil && *obj.FlatFee.Value > 0 {
			return false, fmt.Sprintf("端点含固定费用 $%g（非免费）", *obj.FlatFee.Value)
		}
		if obj.Amount != nil && obj.Amount.Value != nil {
			if *obj.Amount.Value == 0 {
				return true, ""
			}
			return false, fmt.Sprintf("端点价格为 $%g（非免费）", *obj.Amount.Value)
		}
		if obj.Value != nil {
			if *obj.Value == 0 {
				return true, ""
			}
			return false, fmt.Sprintf("端点价格为 $%g（非免费）", *obj.Value)
		}
	}

	return false, "端点价格结构无法确认为 $0（fail-closed）"
}
