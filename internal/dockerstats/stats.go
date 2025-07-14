package dockerstats

import (
	"encoding/json"
	"io"

	dtypes "github.com/docker/docker/api/types"
)

type Stats struct {
	Name           string
	CPUPercent     float64
	MemPercent     float64
	MemBytes       float64
	DiskReadBytes  float64
	DiskWriteBytes float64
	NetRxBytes     float64
	NetTxBytes     float64
}

func Decode(r io.Reader) (*dtypes.StatsJSON, error) {
	var s dtypes.StatsJSON
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return nil, err
	}
	return &s, nil
}

func CPUPercent(s *dtypes.StatsJSON) float64 {
	cpuDelta := float64(s.CPUStats.CPUUsage.TotalUsage) -
		float64(s.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(s.CPUStats.SystemUsage) -
		float64(s.PreCPUStats.SystemUsage)

	numCPUs := float64(s.CPUStats.OnlineCPUs)
	if numCPUs == 0 {
		numCPUs = float64(len(s.CPUStats.CPUUsage.PercpuUsage))
	}
	return (cpuDelta / systemDelta) * numCPUs * 100.0
}

func MemPercent(s *dtypes.StatsJSON) float64 {
	cache := s.MemoryStats.Stats["cache"]
	used := float64(s.MemoryStats.Usage) - float64(cache)
	limit := float64(s.MemoryStats.Limit)
	if limit == 0 {
		return 0
	}
	return (used / limit) * 100.0
}

func MemBytes(s *dtypes.StatsJSON) float64 {
	cache := s.MemoryStats.Stats["cache"]
	return float64(s.MemoryStats.Usage) - float64(cache)
}

func DiskIO(s *dtypes.StatsJSON) (readBytes, writeBytes float64) {
	for _, entry := range s.BlkioStats.IoServiceBytesRecursive {
		switch entry.Op {
		case "Read":
			readBytes += float64(entry.Value)
		case "Write":
			writeBytes += float64(entry.Value)
		}
	}
	return
}

func NetworkIO(s *dtypes.StatsJSON) (rxBytes, txBytes float64) {
	for _, iface := range s.Networks {
		rxBytes += float64(iface.RxBytes)
		txBytes += float64(iface.TxBytes)
	}
	return
}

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
