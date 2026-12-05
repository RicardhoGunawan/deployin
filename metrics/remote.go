package metrics

import (
	"strconv"
	"strings"
)

// RemoteCommand samples a Linux host in one round trip; RemoteHost reads its output.
const RemoteCommand = `head -1 /proc/stat; sleep 0.5; head -1 /proc/stat; grep -E '^(MemTotal|MemAvailable):' /proc/meminfo; df -kP / | tail -1`

func RemoteHost(output string) Host {
	var host Host
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) < 5 {
		return host
	}

	idle1, total1, ok1 := parseCPU(lines[0])
	idle2, total2, ok2 := parseCPU(lines[1])
	if ok1 && ok2 && total2 > total1 {
		pct := 100 * (1 - float64(idle2-idle1)/float64(total2-total1))
		host.CPUPct = &pct
	}

	var total, available int64
	for _, line := range lines[2:4] {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		kb, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			total = kb * 1024
		case "MemAvailable:":
			available = kb * 1024
		}
	}
	if total > 0 {
		used := total - available
		host.MemBytes, host.MemLimit = &used, &total
	}

	// df -kP: filesystem, 1K-blocks, used, available, capacity, mount
	if fields := strings.Fields(lines[4]); len(fields) >= 4 {
		blocks, _ := strconv.ParseInt(fields[1], 10, 64)
		free, _ := strconv.ParseInt(fields[3], 10, 64)
		host.DiskTotal = blocks * 1024
		host.DiskUsed = (blocks - free) * 1024
	}

	return host
}
