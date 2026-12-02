# Prometheus System Exporter

## Permissions
The exporter needs to be run as a root user or admin on windows, this allows the collector the gather the required information to report
metrics.

## Service
You typically want to set the exporter up to run as a service so you do not need to start it manually each time the system starts.

### Linux
to add the exporter as a service, create the file /etc/systemd/system/prometheus-system-exporter.service and add the following content to the file, then save it.

```ini
[Unit]
Description=System Prometheus Exporter
After=network.target

[Service]
Type=simple
User=root
ExecStart=/usr/sbin/prometheus-system-exporter
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Then enable and start it:

```
sudo systemctl daemon-reload
sudo systemctl enable --now prometheus-system-exporter
```

### Windows
Add this later

## Enabling specific stats
Before running the program you should check the settings.ini file located at /etc/prometheus-system-exporter/settings.ini
Enable  any non default stats you would like to have exported to prometheus
Disable any collectors you don't want by specifying the value as false or by commenting out the line with a # at the beginning of the line

On Linux, if this file doesn't exist yet, the exporter will create the directory and a default settings.ini for you on first run.

### Disk space percentage
Exports the used space percentage of each mounted filesystem, as reported by `df`, when `disk_space_percentage` is true. Only filesystems whose device starts with one of the comma separated `allowed_prefixes` are exported:

```ini
[collectors]
disk_space_percentage = true

[drives]
allowed_prefixes = /dev/vda,/dev/mapper/
```

| Metric | Labels | Value |
| --- | --- | --- |
| `hdstats_used_percent` | `device` (ex `vda1`), `mountpoint` (ex `/`) | used percentage, 0-100 |

Filesystems that are unmounted are removed from the metrics. For example, alert on any disk over 90% full with `hdstats_used_percent > 90`.

### mdadm raid status
Exports the status of Linux software (md) raid arrays using `mdadm --detail`. It is disabled by default. `mdadm` must be installed, and the exporter must run as root to read the arrays.

To enable it, set `mdadm_raid_status` to true and list your arrays in `md_devices` as a comma separated list:

```ini
[collectors]
mdadm_raid_status = true

[drives]
md_devices = /dev/md0,/dev/md1
```

If your settings.ini was created before this collector was added, these two keys will not be in it, so add them by hand.

The exported metrics, where `name` is the array name such as `md0`:

| Metric | Labels | Value |
| --- | --- | --- |
| `mdadm_raid_level` | `name`, `level` (ex `raid1`) | always 1 |
| `mdadm_raid_devices` | `name` | number of raid devices |
| `mdadm_total_devices` | `name` | total devices, including spares |
| `mdadm_state` | `name`, `state` (ex `clean`, `clean, degraded`) | always 1 |
| `mdadm_disk_info` | `name`, `raiddevice`, `state`, `device` | always 1, one series per disk in the array |

Spare and faulty disks have a `raiddevice` of `-`, and removed slots have an empty `device`. If an array can't be read, its metrics are removed, so you can alert on a degraded array with `mdadm_state{state=~".*degraded.*"}` and on a missing array with `absent(mdadm_raid_devices{name="md0"})`.

## Source settings

By default the source port is 9091, this needs to be specified in the source in your graphing app such as Grafana and can also be updated in the settings file

## Installation
the exporter WILL BE registered as a service but prometheus need to also be running and you need to modify your /etc/prometheus/prometheus.yml file for prometheus to export your custom stats
you should add a target in your jobs section specifying the port number indicated in your /etc/prometheus-system-exporter/settings.ini file, if you have not changed the default port then this will be 9091.
an example of the section in the prometheus.yml file is below.

  - job_name: node
    # If prometheus-node-exporter is installed, grab stats about the local
    # machine by default.
    static_configs:
            - targets: ['localhost:9100','localhost:9091']
