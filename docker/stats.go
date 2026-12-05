package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type Usage struct {
	CPUPct   float64
	MemBytes int64
	MemLimit int64
	NetRx    int64
	NetTx    int64
	BlkRead  int64
	BlkWrite int64
}

// ServiceUsage samples every running managed container at once, keyed by the paas.service label.
func (e Engine) ServiceUsage(ctx context.Context) (map[string]Usage, error) {
	res, err := e.docker().EnsureSuccessful().Run(ctx, "docker", "ps", "--filter", "label=paas.service", "--format", `{{.Names}}	{{.Label "paas.service"}}`)
	if err != nil {
		return nil, err
	}

	services := map[string]string{}
	names := []string{}
	for line := range strings.Lines(res.Output) {
		name, service, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if ok {
			services[name] = service
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return map[string]Usage{}, nil
	}

	res, err = e.docker().EnsureSuccessful().Run(ctx, "docker", append([]string{"stats", "--no-stream", "--format", "{{json .}}"}, names...)...)
	if err != nil {
		return nil, err
	}

	usage := map[string]Usage{}
	for line := range strings.Lines(res.Output) {
		var raw struct{ Name, CPUPerc, MemUsage, NetIO, BlockIO string }
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return nil, fmt.Errorf("decoding docker stats: %w", err)
		}

		u := Usage{}
		u.CPUPct, _ = strconv.ParseFloat(strings.TrimSuffix(raw.CPUPerc, "%"), 64)
		u.MemBytes, u.MemLimit = pair(raw.MemUsage)
		u.NetRx, u.NetTx = pair(raw.NetIO)
		u.BlkRead, u.BlkWrite = pair(raw.BlockIO)
		total := usage[services[raw.Name]]
		total.CPUPct += u.CPUPct
		total.MemBytes += u.MemBytes
		total.MemLimit = max(total.MemLimit, u.MemLimit)
		total.NetRx += u.NetRx
		total.NetTx += u.NetTx
		total.BlkRead += u.BlkRead
		total.BlkWrite += u.BlkWrite
		usage[services[raw.Name]] = total
	}

	return usage, nil
}

func pair(text string) (int64, int64) {
	a, b, _ := strings.Cut(text, "/")

	return ParseBytes(a), ParseBytes(b)
}

var units = map[string]float64{
	"b": 1, "kb": 1e3, "mb": 1e6, "gb": 1e9, "tb": 1e12,
	"kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30, "tib": 1 << 40,
}

// ParseBytes reads sizes as docker prints them, like "1.5MiB" or "12kB"; it returns 0 for anything else.
func ParseBytes(text string) int64 {
	text = strings.TrimSpace(text)
	i := strings.IndexFunc(text, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if i <= 0 {
		return 0
	}

	value, err := strconv.ParseFloat(text[:i], 64)
	multiplier, ok := units[strings.ToLower(text[i:])]
	if err != nil || !ok {
		return 0
	}

	return int64(value * multiplier)
}
