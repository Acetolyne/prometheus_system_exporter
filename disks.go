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

type harddrive struct {
	device string
}

func ExportDisks() {
	setting_disk_percentage, _ := Cfg.Section("collectors").Key("disk_space_percentage").Bool()
	setting_disk_prefixes := Cfg.Section("drives").Key("allowed_prefixes").String()

	//Disk percentage collector
	if setting_disk_percentage {
		log.Println("Disk space percentage collector enabled")

		out, err := exec.Command("df", "-h").Output()
		if err != nil {
			log.Println(err)
		}
		dfout := strings.Split(string(out[:]), "\n")
		prefixes := strings.Split(string(setting_disk_prefixes[:]), ",")
		for _, d := range dfout {
			for _, pre := range prefixes {
				if strings.HasPrefix(d, strings.TrimSpace(pre)) {
					curdev := strings.Fields(d)
					if len(curdev) < 6 {
						log.Println("Unexpected df output line, skipping:", d)
						continue
					}
					hd := harddrive{
						device: curdev[0], //device ex /dev/sda1
					}

					tempcollector := prometheus.NewGauge(prometheus.GaugeOpts{
						Name: "hdstats_" + hd.device[strings.LastIndex(hd.device, "/")+1:],
						Help: "percentage for mountpoint " + hd.device,
					})
					//@todo construct prometheus stat name from either device or mountpoint based on the configuration file
					//register if not already registered
					err := prometheus.DefaultRegisterer.Register(tempcollector)
					if err != nil {
						log.Println("RegistrationError", err)
					}
					//Start go routine to keep sending stats for each device sending in current tempcollector object and hd.device
					go func(gauge prometheus.Gauge, dev string) {
						for {
							updateDiskGauge(gauge, dev)
							time.Sleep(time.Duration(Delay) * time.Second)
						}
					}(tempcollector, hd.device)

				}
			}
		}
	}
}

// updateDiskGauge runs df for a single device and sets the gauge to its used percentage.
// Errors and malformed output are logged and the gauge is left unchanged.
func updateDiskGauge(gauge prometheus.Gauge, dev string) {
	out, err := exec.Command("df", "-h", dev).Output()
	if err != nil {
		log.Println("df failed for", dev, err)
		return
	}
	dfout := strings.Split(string(out[:]), "\n")
	if len(dfout) < 2 {
		log.Println("Unexpected df output for", dev)
		return
	}
	curdev := strings.Fields(dfout[1])
	if len(curdev) < 6 {
		log.Println("Unexpected df output for", dev, ":", dfout[1])
		return
	}
	percent, err := strconv.ParseFloat(strings.ReplaceAll(curdev[4], "%", ""), 64)
	if err != nil {
		log.Println("Error converting disk used percentage to float for", dev, err)
		return
	}
	gauge.Set(percent)
}
