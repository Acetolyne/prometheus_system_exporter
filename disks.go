//go:build !windows

package main

import (
	"log"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// diskUsedPercent is the used space percentage of each mounted filesystem that
// matches one of the allowed_prefixes, as reported by df.
var diskUsedPercent = prometheus.NewGaugeVec(prometheus.GaugeOpts{
	Name: "hdstats_used_percent",
	Help: "Used space percentage of a mounted filesystem, as reported by df",
}, []string{"device", "mountpoint"})

// dfEntry is one filesystem line of `df -P` output.
type dfEntry struct {
	device     string // short device name, ex vda1 for /dev/vda1
	mountpoint string
	percent    float64
}

func ExportDisks() {
	setting_disk_percentage, _ := Cfg.Section("collectors").Key("disk_space_percentage").Bool()
	setting_disk_prefixes := Cfg.Section("drives").Key("allowed_prefixes").String()

	//Disk percentage collector
	if !setting_disk_percentage {
		return
	}
	log.Println("Disk space percentage collector enabled")
	prometheus.MustRegister(diskUsedPercent)

	var prefixes []string
	for _, pre := range strings.Split(setting_disk_prefixes, ",") {
		if pre = strings.TrimSpace(pre); pre != "" {
			prefixes = append(prefixes, pre)
		}
	}

	prev := map[dfEntry]bool{}
	for {
		// -P keeps each filesystem on one line, even with long device names
		out, err := exec.Command("df", "-P").Output()
		if err != nil {
			log.Println("df failed", err)
		} else {
			current := map[dfEntry]bool{}
			for _, e := range parseDf(string(out), prefixes) {
				diskUsedPercent.WithLabelValues(e.device, e.mountpoint).Set(e.percent)
				current[dfEntry{device: e.device, mountpoint: e.mountpoint}] = true
			}
			// drop series for filesystems that are no longer mounted
			for k := range prev {
				if !current[k] {
					diskUsedPercent.DeleteLabelValues(k.device, k.mountpoint)
				}
			}
			prev = current
		}
		time.Sleep(time.Duration(Delay) * time.Second)
	}
}

// parseDf parses `df -P` output and returns the filesystems whose device starts
// with one of prefixes. Lines that can't be parsed are logged and skipped.
func parseDf(out string, prefixes []string) []dfEntry {
	var entries []dfEntry
	for _, line := range strings.Split(out, "\n") {
		matched := false
		for _, pre := range prefixes {
			if strings.HasPrefix(line, pre) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			log.Println("Unexpected df output line, skipping:", line)
			continue
		}
		percent, err := strconv.ParseFloat(strings.TrimSuffix(fields[4], "%"), 64)
		if err != nil {
			log.Println("Error converting disk used percentage to float for", fields[0], err)
			continue
		}
		entries = append(entries, dfEntry{
			device:     fields[0][strings.LastIndex(fields[0], "/")+1:],
			mountpoint: strings.Join(fields[5:], " "), // mountpoints may contain spaces
			percent:    percent,
		})
	}
	return entries
}

// mdArray holds the parsed output of `mdadm --detail` for one md raid array.
type mdArray struct {
	raidLevel    string
	raidDevices  float64
	totalDevices float64
	state        string
	disks        []mdDisk
}

// mdDisk is one row of the disk table at the bottom of `mdadm --detail`.
type mdDisk struct {
	raidDevice string // RaidDevice column, "-" for spares and some failed disks
	state      string // ex "active sync", "spare", "faulty", "removed"
	device     string // ex /dev/sda1, empty for removed slots
}

var (
	mdRaidLevel = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mdadm_raid_level",
		Help: "Raid level of the md array, always 1, the level is in the level label",
	}, []string{"name", "level"})
	mdRaidDevices = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mdadm_raid_devices",
		Help: "Number of raid devices the md array is configured with",
	}, []string{"name"})
	mdTotalDevices = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mdadm_total_devices",
		Help: "Total number of devices currently in the md array, including spares",
	}, []string{"name"})
	mdState = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mdadm_state",
		Help: "State of the md array, always 1, the state is in the state label ex clean, degraded",
	}, []string{"name", "state"})
	mdDiskInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "mdadm_disk_info",
		Help: "One series per disk in the md array, always 1, details are in the labels",
	}, []string{"name", "raiddevice", "state", "device"})
)

// ExportMdadm exports the status of the md raid arrays listed in md_devices using mdadm --detail
func ExportMdadm() {
	setting_mdadm, _ := Cfg.Section("collectors").Key("mdadm_raid_status").Bool()
	if !setting_mdadm {
		return
	}
	log.Println("mdadm raid status collector enabled")

	var devices []string
	for _, dev := range strings.Split(Cfg.Section("drives").Key("md_devices").String(), ",") {
		dev = strings.TrimSpace(dev)
		if dev == "" {
			continue
		}
		if !strings.HasPrefix(dev, "/dev/") {
			log.Println("md_devices entry must start with /dev/, skipping:", dev)
			continue
		}
		devices = append(devices, dev)
	}
	if len(devices) == 0 {
		log.Println("mdadm_raid_status is enabled but md_devices is empty, nothing to export")
		return
	}

	prometheus.MustRegister(mdRaidLevel, mdRaidDevices, mdTotalDevices, mdState, mdDiskInfo)

	// label sets set on the previous run for each array, so values that changed
	// (ex state going from clean to degraded) don't stay behind as stale series
	prevLevel := map[string]string{}
	prevState := map[string]string{}
	prevDisks := map[string][]mdDisk{}

	for {
		for _, dev := range devices {
			name := dev[strings.LastIndex(dev, "/")+1:]

			// mdadm only sets a non zero exit status for array health with --test,
			// so an error here means mdadm itself failed but keep any output it gave
			out, err := exec.Command("mdadm", "--detail", dev).Output()
			if err != nil {
				log.Println("mdadm --detail failed for", dev, err)
			}
			arr, ok := parseMdadmDetail(string(out))
			if !ok {
				// drop the array's series so a missing array shows up as absent instead of stale
				log.Println("Unable to parse mdadm --detail output for", dev)
				mdRaidLevel.DeleteLabelValues(name, prevLevel[name])
				mdState.DeleteLabelValues(name, prevState[name])
				mdRaidDevices.DeleteLabelValues(name)
				mdTotalDevices.DeleteLabelValues(name)
				for _, d := range prevDisks[name] {
					mdDiskInfo.DeleteLabelValues(name, d.raidDevice, d.state, d.device)
				}
				delete(prevLevel, name)
				delete(prevState, name)
				delete(prevDisks, name)
				continue
			}

			if old, seen := prevLevel[name]; seen && old != arr.raidLevel {
				mdRaidLevel.DeleteLabelValues(name, old)
			}
			mdRaidLevel.WithLabelValues(name, arr.raidLevel).Set(1)
			prevLevel[name] = arr.raidLevel

			if old, seen := prevState[name]; seen && old != arr.state {
				mdState.DeleteLabelValues(name, old)
			}
			mdState.WithLabelValues(name, arr.state).Set(1)
			prevState[name] = arr.state

			mdRaidDevices.WithLabelValues(name).Set(arr.raidDevices)
			mdTotalDevices.WithLabelValues(name).Set(arr.totalDevices)

			current := map[mdDisk]bool{}
			for _, d := range arr.disks {
				current[d] = true
				mdDiskInfo.WithLabelValues(name, d.raidDevice, d.state, d.device).Set(1)
			}
			for _, d := range prevDisks[name] {
				if !current[d] {
					mdDiskInfo.DeleteLabelValues(name, d.raidDevice, d.state, d.device)
				}
			}
			prevDisks[name] = arr.disks
		}
		time.Sleep(time.Duration(Delay) * time.Second)
	}
}

// parseMdadmDetail parses the output of `mdadm --detail /dev/mdX`.
// It returns false if the output does not contain the fields we export.
//
// Example of the part of the output it reads:
//
//	    Raid Level : raid1
//	  Raid Devices : 2
//	 Total Devices : 3
//	         State : clean, degraded
//	...
//	Number   Major   Minor   RaidDevice State
//	   0       8        1        0      active sync   /dev/sda1
//	   -       0        0        1      removed
//	   2       8       33        -      spare   /dev/sdc1
func parseMdadmDetail(out string) (mdArray, bool) {
	var arr mdArray
	var haveLevel, haveRaidDevices, haveTotalDevices, haveState bool
	inDiskTable := false

	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if inDiskTable {
			// Number Major Minor RaidDevice State... [device]
			fields := strings.Fields(trimmed)
			if len(fields) < 5 {
				continue
			}
			disk := mdDisk{raidDevice: fields[3]}
			stateFields := fields[4:]
			if last := stateFields[len(stateFields)-1]; strings.HasPrefix(last, "/dev/") {
				disk.device = last
				stateFields = stateFields[:len(stateFields)-1]
			}
			disk.state = strings.Join(stateFields, " ")
			arr.disks = append(arr.disks, disk)
			continue
		}

		if strings.HasPrefix(trimmed, "Number") && strings.Contains(trimmed, "RaidDevice") {
			inDiskTable = true
			continue
		}

		key, value, found := strings.Cut(trimmed, ":")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		switch key {
		case "Raid Level":
			arr.raidLevel = value
			haveLevel = true
		case "Raid Devices":
			if n, err := strconv.ParseFloat(value, 64); err == nil {
				arr.raidDevices = n
				haveRaidDevices = true
			}
		case "Total Devices":
			if n, err := strconv.ParseFloat(value, 64); err == nil {
				arr.totalDevices = n
				haveTotalDevices = true
			}
		case "State":
			arr.state = value
			haveState = true
		}
	}

	return arr, haveLevel && haveRaidDevices && haveTotalDevices && haveState
}
