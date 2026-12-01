//go:build !windows

package main

import (
	"log"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type memory struct {
	total string
	used  string
}

func ExportMemory() {
	setting_memory_percentage, _ := Cfg.Section("collectors").Key("memory_percentage").Bool()

	//@todo export other stats as well like total memory etc
	//Disk percentage collector
	if setting_memory_percentage {
		log.Println("Memory percentage collector enabled")

		tempcollector := prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "mem_used_percentage",
			Help: "current memory used in percentage",
		})
		//register if not already registered
		err := prometheus.DefaultRegisterer.Register(tempcollector)
		if err != nil {
			log.Println("RegistrationError", err)
		}
		for {

			out, err := exec.Command("free").Output()
			if err != nil {
				log.Println(err)
			}
			dfout := strings.Split(string(out[:]), "\n")
			for _, d := range dfout {
				if strings.HasPrefix(d, "Mem:") {
					curdev := strings.Fields(d)
					// free columns: Mem: total used free shared buff/cache available
					if len(curdev) < 3 {
						log.Println("Unexpected free output line, skipping:", d)
						continue
					}
					mem := memory{
						total: curdev[1],
						used:  curdev[2],
					}

					used, err := strconv.ParseFloat(mem.used, 64)
					if err != nil {
						log.Println("Error converting used memory to float", err)
						continue
					}
					total, err := strconv.ParseFloat(mem.total, 64)
					if err != nil {
						log.Println("Error converting total memory to float", err)
						continue
					}
					if total <= 0 {
						log.Println("Total memory reported as", mem.total, "- skipping update")
						continue
					}
					large_percent := used / total * 10000
					//fmt.Println(large_percent)
					small_percent := int(math.Round(large_percent))
					percent := float64(small_percent) / 100
					//fmt.Println(percent)
					tempcollector.Set(percent)
				}
			}
			time.Sleep(time.Duration(Delay) * time.Second)
		}
	}
}
