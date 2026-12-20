// Package dockerstats provides pure functions for parsing Docker stats API
// responses into usable metrics values. All functions are side-effect-free
// and unit-testable with fixture JSON.
package dockerstats

import (
	"encoding/json"
	"io"
	"strings"

	dtypes "github.com/docker/docker/api/types"
)

// Stats is a decoded snapshot from the Docker stats stream.
type Stats struct {
	Name          string
	CPUPercent    float64
	MemPercent    float64
	MemBytes      float64
	DiskReadBytes float64
	DiskWriteBytes float64
	NetRxBytes    float64
	NetTxBytes    float64
}

// Decode reads a single JSON frame from the Docker stats stream and returns
// a populated Stats struct. The caller is responsible for closing r.
func Decode(r io.Reader) (*dtypes.StatsJSON, error) {
	var s dtypes.StatsJSON
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return nil, err
	}
	return &s, nil
}

// CPUPercent calculates CPU usage percentage matching Docker's own `docker stats`
// formula: delta of container CPU time / delta of system CPU time * num CPUs * 100.
func CPUPercent(s *dtypes.StatsJSON) float64 {
	cpuDelta := float64(s.CPUStats.CPUUsage.TotalUsage) -
		float64(s.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(s.CPUStats.SystemUsage) -
		float64(s.PreCPUStats.SystemUsage)

	numCPUs := float64(s.CPUStats.OnlineCPUs)
	if numCPUs == 0 {
		numCPUs = float64(len(s.CPUStats.CPUUsage.PercpuUsage))
	}
	if systemDelta <= 0 || cpuDelta < 0 {
		return 0
	}
	return (cpuDelta / systemDelta) * numCPUs * 100.0
}

// workingSetBytes prefers cgroup v1 and v2 inactive file counts over legacy cache.
func workingSetBytes(s *dtypes.StatsJSON) uint64 {
	usage := s.MemoryStats.Usage
	for _, key := range []string{"total_inactive_file", "inactive_file", "cache"} {
		if value, ok := s.MemoryStats.Stats[key]; ok {
			if value <= usage {
				return usage - value
			}
			return usage
		}
	}
	return usage
}

// MemPercent returns the working set as a percentage of the memory limit.
func MemPercent(s *dtypes.StatsJSON) float64 {
	if s.MemoryStats.Limit == 0 {
		return 0
	}
	return MemBytes(s) / float64(s.MemoryStats.Limit) * 100
}

// MemBytes returns the working-set memory usage in bytes.
func MemBytes(s *dtypes.StatsJSON) float64 {
	return float64(workingSetBytes(s))
}

// DiskIO returns cumulative read and write bytes across all block devices.
func DiskIO(s *dtypes.StatsJSON) (readBytes, writeBytes float64) {
	for _, entry := range s.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(entry.Op) {
		case "read":
			readBytes += float64(entry.Value)
		case "write":
			writeBytes += float64(entry.Value)
		}
	}
	return
}

// NetworkIO returns cumulative rx and tx bytes summed across all network interfaces.
func NetworkIO(s *dtypes.StatsJSON) (rxBytes, txBytes float64) {
	for _, iface := range s.Networks {
		rxBytes += float64(iface.RxBytes)
		txBytes += float64(iface.TxBytes)
	}
	return
}

// Parse combines all calculation functions into a single Stats value.
func Parse(name string, s *dtypes.StatsJSON) Stats {
	read, write := DiskIO(s)
	rx, tx := NetworkIO(s)
	return Stats{
		Name:           name,
		CPUPercent:     CPUPercent(s),
		MemPercent:     MemPercent(s),
		MemBytes:       MemBytes(s),
		DiskReadBytes:  read,
		DiskWriteBytes: write,
		NetRxBytes:     rx,
		NetTxBytes:     tx,
	}
}
