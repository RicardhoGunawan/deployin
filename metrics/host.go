// Package metrics reads the host's CPU, memory and disk usage.
package metrics

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Host struct {
	CPUPct    *float64
	MemBytes  *int64
	MemLimit  *int64
	DiskUsed  int64
	DiskTotal int64
}

// ReadHost samples /proc where it exists (Linux), and only the disk elsewhere, such as Docker Desktop on macOS.
func ReadHost(ctx context.Context, diskPath string) (Host, error) {
	var host Host

	var fs syscall.Statfs_t
	if err := syscall.Statfs(diskPath, &fs); err != nil {
		return host, err
	}
	host.DiskTotal = int64(fs.Blocks) * int64(fs.Bsize)
	host.DiskUsed = host.DiskTotal - int64(fs.Bavail)*int64(fs.Bsize)

	if total, available, ok := memInfo(); ok {
		used := total - available
		host.MemBytes, host.MemLimit = &used, &total
	}

	if idle1, total1, ok := cpuTimes(); ok {
		select {
		case <-ctx.Done():
			return host, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		if idle2, total2, ok := cpuTimes(); ok && total2 > total1 {
			pct := 100 * (1 - float64(idle2-idle1)/float64(total2-total1))
			host.CPUPct = &pct
		}
	}

	return host, nil
}

func memInfo() (total, available int64, ok bool) {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, false
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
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

	return total, available, total > 0
}

// cpuTimes returns the idle and total jiffies of the "cpu" line in /proc/stat.
func cpuTimes() (idle, total uint64, ok bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, false
	}

	line, _, _ := strings.Cut(string(data), "\n")

	return parseCPU(line)
}

func parseCPU(line string) (idle, total uint64, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, false
	}

	for i, field := range fields[1:] {
		v, _ := strconv.ParseUint(field, 10, 64)
		total += v
		if i == 3 || i == 4 {
			idle += v
		}
	}

	return idle, total, true
}
