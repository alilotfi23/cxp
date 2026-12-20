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

// MemPercent returns used memory as a percentage of the container's memory limit.
func MemPercent(s *dtypes.StatsJSON) float64 {
	// MemoryStats.Usage includes cache; subtract cache for "real" usage.
	cache := s.MemoryStats.Stats["cache"]
	used := float64(s.MemoryStats.Usage) - float64(cache)
	limit := float64(s.MemoryStats.Limit)
	if limit == 0 {
		return 0
	}
	return (used / limit) * 100.0
}

// MemBytes returns the working-set memory usage in bytes (usage minus cache).
func MemBytes(s *dtypes.StatsJSON) float64 {
	cache := s.MemoryStats.Stats["cache"]
	return float64(s.MemoryStats.Usage) - float64(cache)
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
