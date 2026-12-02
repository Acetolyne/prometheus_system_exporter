//go:build !windows

package main

import (
	"reflect"
	"testing"
)

const mdadmCleanOutput = `/dev/md0:
           Version : 1.2
     Creation Time : Mon Jan  1 10:00:00 2024
        Raid Level : raid1
        Array Size : 976630464 (931.39 GiB 1000.07 GB)
     Used Dev Size : 976630464 (931.39 GiB 1000.07 GB)
      Raid Devices : 2
     Total Devices : 2
       Persistence : Superblock is persistent

     Intent Bitmap : Internal

       Update Time : Mon Dec  1 12:00:00 2026
             State : clean
    Active Devices : 2
   Working Devices : 2
    Failed Devices : 0
     Spare Devices : 0

Consistency Policy : bitmap

              Name : host:0  (local to host host)
              UUID : 3b1a2c4d:5e6f7a8b:9c0d1e2f:3a4b5c6d
            Events : 1234

    Number   Major   Minor   RaidDevice State
       0       8        1        0      active sync   /dev/sda1
       1       8       17        1      active sync   /dev/sdb1
`

const mdadmDegradedOutput = `/dev/md1:
           Version : 1.2
        Raid Level : raid5
      Raid Devices : 3
     Total Devices : 3
             State : clean, degraded
    Active Devices : 2
   Working Devices : 2
    Failed Devices : 1
     Spare Devices : 1

    Number   Major   Minor   RaidDevice State
       0       8        1        0      active sync   /dev/sda1
       -       0        0        1      removed
       2       8       33        2      active sync   /dev/sdc1

       1       8       17        -      faulty   /dev/sdb1
       3       8       49        -      spare   /dev/sdd1
`

func TestParseMdadmDetailClean(t *testing.T) {
	arr, ok := parseMdadmDetail(mdadmCleanOutput)
	if !ok {
		t.Fatal("expected clean output to parse")
	}
	want := mdArray{
		raidLevel:    "raid1",
		raidDevices:  2,
		totalDevices: 2,
		state:        "clean",
		disks: []mdDisk{
			{raidDevice: "0", state: "active sync", device: "/dev/sda1"},
			{raidDevice: "1", state: "active sync", device: "/dev/sdb1"},
		},
	}
	if !reflect.DeepEqual(arr, want) {
		t.Errorf("got %+v\nwant %+v", arr, want)
	}
}

func TestParseMdadmDetailDegraded(t *testing.T) {
	arr, ok := parseMdadmDetail(mdadmDegradedOutput)
	if !ok {
		t.Fatal("expected degraded output to parse")
	}
	want := mdArray{
		raidLevel:    "raid5",
		raidDevices:  3,
		totalDevices: 3,
		state:        "clean, degraded",
		disks: []mdDisk{
			{raidDevice: "0", state: "active sync", device: "/dev/sda1"},
			{raidDevice: "1", state: "removed", device: ""},
			{raidDevice: "2", state: "active sync", device: "/dev/sdc1"},
			{raidDevice: "-", state: "faulty", device: "/dev/sdb1"},
			{raidDevice: "-", state: "spare", device: "/dev/sdd1"},
		},
	}
	if !reflect.DeepEqual(arr, want) {
		t.Errorf("got %+v\nwant %+v", arr, want)
	}
}

func TestParseMdadmDetailInvalid(t *testing.T) {
	for _, out := range []string{"", "mdadm: cannot open /dev/md9: No such file or directory\n"} {
		if _, ok := parseMdadmDetail(out); ok {
			t.Errorf("expected %q not to parse", out)
		}
	}
}

func TestParseDf(t *testing.T) {
	out := `Filesystem     1024-blocks    Used Available Capacity Mounted on
udev               4017556       0   4017556       0% /dev
/dev/vda1         20466256 8623112  10778288      45% /
/dev/vda15          126678   11840    114838      10% /boot/efi
/dev/vdb1         10255636 1000000   8715068      11% /mnt/my data
/dev/mapper/vg-root 51290592 25645296 23016028   53% /srv
/dev/vdc1 bogus
`
	got := parseDf(out, []string{"/dev/vd", "/dev/mapper/"})
	want := []dfEntry{
		{device: "vda1", mountpoint: "/", percent: 45},
		{device: "vda15", mountpoint: "/boot/efi", percent: 10},
		{device: "vdb1", mountpoint: "/mnt/my data", percent: 11},
		{device: "vg-root", mountpoint: "/srv", percent: 53},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseDf() =\n%+v\nwant\n%+v", got, want)
	}
}
