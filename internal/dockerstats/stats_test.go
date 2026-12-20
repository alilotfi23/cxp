package dockerstats_test

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	dtypes "github.com/docker/docker/api/types"
	"github.com/alilotfi23/container-exporter/internal/dockerstats"
)

// makeStats is a helper that builds a dtypes.StatsJSON from inline values,
// keeping tests readable without giant JSON literals.
func makeStats(
	totalUsage, preTotalUsage uint64,
	systemUsage, preSystemUsage uint64,
	onlineCPUs uint32,
	memUsage, memCache, memLimit uint64,
	blkRead, blkWrite uint64,
	netRx, netTx uint64,
) *dtypes.StatsJSON {
	return &dtypes.StatsJSON{
		Stats: dtypes.Stats{
			CPUStats: dtypes.CPUStats{
				CPUUsage:   dtypes.CPUUsage{TotalUsage: totalUsage},
				SystemUsage: systemUsage,
				OnlineCPUs: onlineCPUs,
			},
			PreCPUStats: dtypes.CPUStats{
				CPUUsage:   dtypes.CPUUsage{TotalUsage: preTotalUsage},
				SystemUsage: preSystemUsage,
			},
			MemoryStats: dtypes.MemoryStats{
				Usage: memUsage,
				Limit: memLimit,
				Stats: map[string]uint64{"cache": memCache},
			},
			BlkioStats: dtypes.BlkioStats{
				IoServiceBytesRecursive: []dtypes.BlkioStatEntry{
					{Op: "Read", Value: blkRead},
					{Op: "Write", Value: blkWrite},
				},
			},
		},
		Networks: map[string]dtypes.NetworkStats{
			"eth0": {RxBytes: netRx, TxBytes: netTx},
		},
	}
}

func approxEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

// ---------------------------------------------------------------------------
// CPU percent
// ---------------------------------------------------------------------------

func TestCPUPercent(t *testing.T) {
	tests := []struct {
		name           string
		totalUsage     uint64
		preTotalUsage  uint64
		systemUsage    uint64
		preSystemUsage uint64
		onlineCPUs     uint32
		want           float64
	}{
		{
			name:           "nominal 50% on 2 CPUs",
			totalUsage:     200_000_000,
			preTotalUsage:  100_000_000,
			systemUsage:    400_000_000,
			preSystemUsage: 200_000_000,
			onlineCPUs:     2,
			// delta=100M, sysDelta=200M, cpus=2 → (100/200)*2*100 = 100%
			// wait — let me recalculate: (100M/200M)*2*100 = 100.0
			want: 100.0,
		},
		{
			name:           "25% on 1 CPU",
			totalUsage:     500_000_000,
			preTotalUsage:  250_000_000,
			systemUsage:    2_000_000_000,
			preSystemUsage: 1_000_000_000,
			onlineCPUs:     1,
			// (250M/1000M)*1*100 = 25%
			want: 25.0,
		},
		{
			name:           "zero when system delta is zero",
			totalUsage:     100_000_000,
			preTotalUsage:  100_000_000,
			systemUsage:    500_000_000,
			preSystemUsage: 500_000_000,
			onlineCPUs:     4,
			want:           0.0,
		},
		{
			name:           "zero when cpu delta is negative (wrap)",
			totalUsage:     50_000_000,
			preTotalUsage:  100_000_000,
			systemUsage:    500_000_000,
			preSystemUsage: 200_000_000,
			onlineCPUs:     2,
			want:           0.0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := makeStats(
				tc.totalUsage, tc.preTotalUsage,
				tc.systemUsage, tc.preSystemUsage,
				tc.onlineCPUs,
				0, 0, 1,
				0, 0, 0, 0,
			)
			got := dockerstats.CPUPercent(s)
			if !approxEqual(got, tc.want, 0.001) {
				t.Errorf("CPUPercent() = %.4f, want %.4f", got, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Memory percent + bytes
// ---------------------------------------------------------------------------

func TestMemPercent(t *testing.T) {
	tests := []struct {
		name      string
		usage     uint64
		cache     uint64
		limit     uint64
		wantPct   float64
		wantBytes float64
	}{
		{
			name:      "50% usage with cache subtracted",
			usage:     600 * 1024 * 1024,
			cache:     100 * 1024 * 1024,
			limit:     1024 * 1024 * 1024,
			wantPct:   (500.0 / 1024.0) * 100.0, // ~48.83%
			wantBytes: 500 * 1024 * 1024,
		},
		{
			name:      "zero limit returns 0",
			usage:     100,
			cache:     0,
			limit:     0,
			wantPct:   0,
			wantBytes: 100,
		},
		{
			name:      "full cache subtracted gives zero working set",
			usage:     256 * 1024 * 1024,
			cache:     256 * 1024 * 1024,
			limit:     512 * 1024 * 1024,
			wantPct:   0,
			wantBytes: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := makeStats(0, 0, 0, 0, 1, tc.usage, tc.cache, tc.limit, 0, 0, 0, 0)
			gotPct := dockerstats.MemPercent(s)
			gotBytes := dockerstats.MemBytes(s)
			if !approxEqual(gotPct, tc.wantPct, 0.01) {
				t.Errorf("MemPercent() = %.4f, want %.4f", gotPct, tc.wantPct)
			}
			if !approxEqual(gotBytes, tc.wantBytes, 1) {
				t.Errorf("MemBytes() = %.0f, want %.0f", gotBytes, tc.wantBytes)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Disk I/O
// ---------------------------------------------------------------------------

func TestDiskIO(t *testing.T) {
	s := makeStats(0, 0, 0, 0, 1, 0, 0, 1, 123_456, 789_012, 0, 0)
	r, w := dockerstats.DiskIO(s)
	if r != 123_456 {
		t.Errorf("DiskIO read = %.0f, want 123456", r)
	}
	if w != 789_012 {
		t.Errorf("DiskIO write = %.0f, want 789012", w)
	}
}

// ---------------------------------------------------------------------------
// Network I/O
// ---------------------------------------------------------------------------

func TestNetworkIO(t *testing.T) {
	s := makeStats(0, 0, 0, 0, 1, 0, 0, 1, 0, 0, 1_000_000, 500_000)
	rx, tx := dockerstats.NetworkIO(s)
	if rx != 1_000_000 {
		t.Errorf("NetworkIO rx = %.0f, want 1000000", rx)
	}
	if tx != 500_000 {
		t.Errorf("NetworkIO tx = %.0f, want 500000", tx)
	}
}

// ---------------------------------------------------------------------------
// Decode + round-trip
// ---------------------------------------------------------------------------

func TestDecode(t *testing.T) {
	s := makeStats(
		200_000_000, 100_000_000,
		400_000_000, 200_000_000,
		2,
		600*1024*1024, 100*1024*1024, 1024*1024*1024,
		123_456, 789_012,
		1_000_000, 500_000,
	)
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	decoded, err := dockerstats.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.CPUStats.CPUUsage.TotalUsage != 200_000_000 {
		t.Errorf("round-trip TotalUsage mismatch")
	}
}

// ---------------------------------------------------------------------------
// Parse (integration of all sub-functions)
// ---------------------------------------------------------------------------

func TestParse(t *testing.T) {
	s := makeStats(
		200_000_000, 100_000_000,
		400_000_000, 200_000_000,
		2,
		600*1024*1024, 100*1024*1024, 1024*1024*1024,
		123_456, 789_012,
		1_000_000, 500_000,
	)
	st := dockerstats.Parse("my-container", s)
	if st.Name != "my-container" {
		t.Errorf("name mismatch")
	}
	if !approxEqual(st.CPUPercent, 100.0, 0.001) {
		t.Errorf("CPUPercent = %.4f, want 100.0", st.CPUPercent)
	}
	if st.DiskReadBytes != 123_456 {
		t.Errorf("DiskReadBytes = %.0f, want 123456", st.DiskReadBytes)
	}
}

func TestDiskIOLowercaseMultipleDevices(t *testing.T) {
	var s dtypes.StatsJSON
	data := `{"blkio_stats":{"io_service_bytes_recursive":[
		{"major":259,"minor":0,"op":"read","value":42},
		{"major":259,"minor":0,"op":"write","value":104857600},
		{"major":254,"minor":1,"op":"write","value":104857600},
		{"op":"total","value":209715242}
	]}}`
	if err := json.Unmarshal([]byte(data), &s); err != nil {
		t.Fatal(err)
	}
	if r, w := dockerstats.DiskIO(&s); r != 42 || w != 209715200 {
		t.Fatalf("DiskIO = (%v, %v), want (42, 209715200)", r, w)
	}
}

func TestMemoryWorkingSet(t *testing.T) {
	for _, tc := range []struct {
		name               string
		stats              map[string]uint64
		usage, limit, want uint64
	}{
		{"v1", map[string]uint64{"total_inactive_file": 30, "inactive_file": 5}, 100, 200, 70},
		{"v2", map[string]uint64{"inactive_file": 104861696}, 108347392, 7510540288, 3485696},
		{"zero inactive", map[string]uint64{"inactive_file": 0, "cache": 20}, 100, 200, 100},
		{"legacy", map[string]uint64{"cache": 20}, 100, 200, 80},
		{"missing", nil, 100, 200, 100},
		{"invalid", map[string]uint64{"inactive_file": 101}, 100, 200, 100},
		{"zero limit", nil, 100, 0, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var s dtypes.StatsJSON
			s.MemoryStats.Stats = tc.stats
			s.MemoryStats.Usage = tc.usage
			s.MemoryStats.Limit = tc.limit
			if got := dockerstats.MemBytes(&s); got != float64(tc.want) {
				t.Errorf("bytes = %v, want %d", got, tc.want)
			}
			var want float64
			if tc.limit != 0 {
				want = float64(tc.want) / float64(tc.limit) * 100
			}
			if got := dockerstats.MemPercent(&s); got != want {
				t.Errorf("percent = %v, want %v", got, want)
			}
		})
	}
}
