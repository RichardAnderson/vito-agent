package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"os"
	"path/filepath"
	"time"

	"github.com/vitodeploy/agent/pkg/config"
	"github.com/vitodeploy/agent/pkg/cpu"
	"github.com/vitodeploy/agent/pkg/disk"
	"github.com/vitodeploy/agent/pkg/host"
	"github.com/vitodeploy/agent/pkg/memory"
)

type Payload struct {
	Load        float64 `json:"load"`
	DiskTotal   string  `json:"disk_total"`
	DiskFree    string  `json:"disk_free"`
	DiskUsed    string  `json:"disk_used"`
	MemoryTotal string  `json:"memory_total"`
	MemoryFree  string  `json:"memory_free"`
	MemoryUsed  string  `json:"memory_used"`

	CPUCores          int       `json:"cpu_cores"`
	CPUPhysicalCores  int       `json:"cpu_physical_cores"`
	CPUUsagePercent   float64   `json:"cpu_usage_percent"`
	CPUPerCoreUsage   []float64 `json:"cpu_per_core_usage_percent"`
	CPUStealPercent   float64   `json:"cpu_steal_percent"`
	MemoryUsedPercent float64   `json:"memory_used_percent"`
	SwapTotal         string    `json:"swap_total"`
	SwapFree          string    `json:"swap_free"`
	SwapUsed          string    `json:"swap_used"`
	SwapUsedPercent   float64   `json:"swap_used_percent"`
	OOMKillCount      int64     `json:"oom_kill_count"`
	UptimeSeconds     float64   `json:"uptime_seconds"`
	RebootRequired    bool      `json:"reboot_required"`
}

const statsRetention = 20 * time.Minute

func statsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}
	return filepath.Join(home, "stats")
}

func pruneOldStats(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-statsRetention)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if filepath.Ext(name) != ".txt" || len(name) < 6 || name[:6] != "stats-" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
	return nil
}

func main() {
	cfg := config.GetConfig()
	dir := statsDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		panic(err)
	}
	for {
		cpuInfo := cpu.GetCPUInfo()
		diskInfo := disk.GetDiskInfo()
		memoryInfo := memory.GetMemoryInfo()
		hostInfo := host.GetHostInfo()
		payload := Payload{
			Load:        cpuInfo.Load,
			DiskTotal:   diskInfo.Total,
			DiskFree:    diskInfo.Free,
			DiskUsed:    diskInfo.Used,
			MemoryTotal: memoryInfo.Total,
			MemoryFree:  memoryInfo.Free,
			MemoryUsed:  memoryInfo.Used,

			CPUCores:          cpuInfo.LogicalCores,
			CPUPhysicalCores:  cpuInfo.PhysicalCores,
			CPUUsagePercent:   cpuInfo.UsagePercent,
			CPUPerCoreUsage:   cpuInfo.PerCoreUsagePercent,
			CPUStealPercent:   cpuInfo.StealPercent,
			MemoryUsedPercent: memoryInfo.UsedPercent,
			SwapTotal:         memoryInfo.SwapTotal,
			SwapFree:          memoryInfo.SwapFree,
			SwapUsed:          memoryInfo.SwapUsed,
			SwapUsedPercent:   memoryInfo.SwapUsedPercent,
			OOMKillCount:      hostInfo.OOMKillCount,
			UptimeSeconds:     hostInfo.UptimeSeconds,
			RebootRequired:    hostInfo.RebootRequired,
		}
		jsonPayload, err := json.Marshal(payload)
		if err != nil {
			panic(err)
		}
		req, err := http.NewRequest("POST", cfg.Url, bytes.NewBuffer(jsonPayload))
		if err != nil {
			panic(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Secret", cfg.Secret)
		dump, err := httputil.DumpRequestOut(req, true)
		if err != nil {
			panic(err)
		}
		filename := filepath.Join(dir, fmt.Sprintf("stats-%s.txt", time.Now().UTC().Format("20060102-150405")))
		if err := os.WriteFile(filename, dump, 0644); err != nil {
			panic(err)
		}
		if err := pruneOldStats(dir); err != nil {
			fmt.Println("Failed to prune old stats:", err)
		}
		fmt.Println("Wrote request to:", filename)
		time.Sleep(time.Minute)
	}
}
