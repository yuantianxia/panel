// Package httpenc shares Accept-Encoding negotiation between the SPA and API.
package httpenc

import (
	"net/http"
	"strconv"
	"strings"
)

// Preferred returns acceptable representations, most preferred first.
// A missing header keeps identity. Explicit coding preferences override '*'.
func Preferred(h http.Header, supported ...string) []string {
	weights := map[string]float64{}
	for _, line := range h.Values("Accept-Encoding") {
		for _, entry := range strings.Split(line, ",") {
			name, params, _ := strings.Cut(entry, ";")
			name = strings.ToLower(strings.TrimSpace(name))
			if name == "" {
				continue
			}
			q := 1.0
			for _, param := range strings.Split(params, ";") {
				key, value, _ := strings.Cut(param, "=")
				if strings.EqualFold(strings.TrimSpace(key), "q") {
					v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
					if err != nil || !(v >= 0 && v <= 1) {
						v = 0
					}
					q = v
				}
			}
			weights[name] = q
		}
	}
	weight := func(k string) float64 {
		if q, ok := weights[k]; ok {
			return q
		}
		if k == "identity" {
			if q, ok := weights["*"]; ok && q == 0 {
				return 0
			}
			return 0.0001 // implicit fallback
		}
		return weights["*"]
	}
	var out []string
	for _, k := range supported {
		if weight(k) <= 0 {
			continue
		}
		i := len(out)
		out = append(out, k)
		for i > 0 && weight(out[i-1]) < weight(k) {
			out[i] = out[i-1]
			i--
		}
		out[i] = k
	}
	return out
}

func Vary(h http.Header) {
	for _, line := range h.Values("Vary") {
		for _, v := range strings.Split(line, ",") {
			if strings.EqualFold(strings.TrimSpace(v), "Accept-Encoding") || strings.TrimSpace(v) == "*" {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Encoding")
}
