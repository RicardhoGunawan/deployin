package metrics

import "testing"

func TestRemoteHostReadsCPUMemoryAndDisk(t *testing.T) {
	host := RemoteHost(`cpu  100 0 100 800 0 0 0 0 0 0
cpu  150 0 150 900 0 0 0 0 0 0
MemTotal:        2000000 kB
MemAvailable:     500000 kB
/dev/sda1  10000000 4000000 6000000 40% /
`)

	if host.CPUPct == nil || *host.CPUPct != 50 {
		t.Errorf("cpu = %v, want 50", host.CPUPct)
	}
	if host.MemBytes == nil || *host.MemBytes != 1500000*1024 || *host.MemLimit != 2000000*1024 {
		t.Errorf("memory = %v / %v", host.MemBytes, host.MemLimit)
	}
	if host.DiskTotal != 10000000*1024 || host.DiskUsed != 4000000*1024 {
		t.Errorf("disk = %d / %d", host.DiskUsed, host.DiskTotal)
	}
	if empty := RemoteHost("nope"); empty.CPUPct != nil || empty.DiskTotal != 0 {
		t.Errorf("expected nothing from bad output, got %+v", empty)
	}
}
