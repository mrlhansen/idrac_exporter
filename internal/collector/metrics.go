package collector

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var trademarkReplacer = strings.NewReplacer("(R)", "", "(TM)", "", "(C)", "")

func cleanTrademarks(s string) string {
	return strings.Join(strings.Fields(trademarkReplacer.Replace(s)), " ")
}

func cleanUnits(s string) string {
	s = strings.ToLower(s)
	switch s {
	case "cel":
		return "c"
	case "watts":
		return "w"
	case "percent":
		return "%"
	}
	return s
}

func health2value(health string) int {
	switch health {
	case "":
		return -1
	case "OK", "GoodInUse":
		return 0
	case "Warning":
		return 1
	case "Critical":
		return 2
	}
	return 10
}

func linkstatus2value(status string) int {
	switch status {
	case "Up", "LinkUp":
		return 1
	}
	return 0
}

func (mc *Collector) NewSystemPowerOn(ch chan<- prometheus.Metric, m *SystemResponse) {
	var value float64
	if m.PowerState == "On" {
		value = 1
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SystemPowerOn,
		prometheus.GaugeValue,
		value,
	)
}

func (mc *Collector) NewSystemHealth(ch chan<- prometheus.Metric, m *SystemResponse) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SystemHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Status.Health,
	)
}

func (mc *Collector) NewSystemIndicatorLED(ch chan<- prometheus.Metric, m *SystemResponse) {
	var value float64
	if m.IndicatorLED != "Off" {
		value = 1
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SystemIndicatorLED,
		prometheus.GaugeValue,
		value,
		m.IndicatorLED,
	)
}

func (mc *Collector) NewSystemIndicatorActive(ch chan<- prometheus.Metric, m *SystemResponse) {
	var value float64
	if m.LocationIndicatorActive == nil {
		return
	}
	if *m.LocationIndicatorActive {
		value = 1
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SystemIndicatorActive,
		prometheus.GaugeValue,
		value,
	)
}

func (mc *Collector) NewSystemMemorySize(ch chan<- prometheus.Metric, m *SystemResponse) {
	if m.MemorySummary == nil {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SystemMemorySize,
		prometheus.GaugeValue,
		m.MemorySummary.TotalSystemMemoryGiB*1073741824,
	)
}

func (mc *Collector) NewSystemCpuCount(ch chan<- prometheus.Metric, m *SystemResponse) {
	if m.ProcessorSummary == nil {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SystemCpuCount,
		prometheus.GaugeValue,
		float64(m.ProcessorSummary.Count),
		cleanTrademarks(m.ProcessorSummary.Model),
	)
}

func (mc *Collector) NewSystemBiosInfo(ch chan<- prometheus.Metric, m *SystemResponse) {
	ch <- prometheus.MustNewConstMetric(
		mc.SystemBiosInfo,
		prometheus.UntypedValue,
		1.0,
		m.BiosVersion,
	)
}

func (mc *Collector) NewSystemMachineInfo(ch chan<- prometheus.Metric, m *SystemResponse) {
	ch <- prometheus.MustNewConstMetric(
		mc.SystemMachineInfo,
		prometheus.UntypedValue,
		1.0,
		strings.TrimSpace(m.Manufacturer),
		strings.TrimSpace(m.Model),
		strings.TrimSpace(m.SerialNumber),
		strings.TrimSpace(m.SKU),
		strings.TrimSpace(m.HostName),
	)
}

func (mc *Collector) NewSensorsTemperature(ch chan<- prometheus.Metric, temperature float64, id, name, context, units string) {
	ch <- prometheus.MustNewConstMetric(
		mc.SensorsTemperature,
		prometheus.GaugeValue,
		temperature,
		id,
		name,
		units,
		strings.ToLower(context),
	)
}

func (mc *Collector) NewSensorsFanHealth(ch chan<- prometheus.Metric, id, name, health string) {
	value := health2value(health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SensorsFanHealth,
		prometheus.GaugeValue,
		float64(value),
		id,
		name,
		health,
	)
}

func (mc *Collector) NewSensorsFanSpeed(ch chan<- prometheus.Metric, speed float64, id, name, units string) {
	ch <- prometheus.MustNewConstMetric(
		mc.SensorsFanSpeed,
		prometheus.GaugeValue,
		speed,
		id,
		name,
		units,
	)
}

func (mc *Collector) NewSensorsVoltage(ch chan<- prometheus.Metric, voltage float64, id, name, units string) {
	ch <- prometheus.MustNewConstMetric(
		mc.SensorsVoltage,
		prometheus.GaugeValue,
		voltage,
		id,
		name,
		units,
	)
}

func (mc *Collector) NewSensorInfo(ch chan<- prometheus.Metric, m *Sensor) {
	ch <- prometheus.MustNewConstMetric(
		mc.SensorInfo,
		prometheus.GaugeValue,
		1.0,
		m.Id,
		m.Name,
		strings.ToLower(m.ReadingType),
		cleanUnits(m.ReadingUnits),
		strings.ToLower(m.PhysicalContext),
	)
}

func (mc *Collector) NewSensorHealth(ch chan<- prometheus.Metric, m *Sensor) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SensorHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		m.Status.Health,
	)
}

func (mc *Collector) NewSensorValue(ch chan<- prometheus.Metric, m *Sensor) {
	ch <- prometheus.MustNewConstMetric(
		mc.SensorValue,
		prometheus.GaugeValue,
		m.Reading,
		m.Id,
	)
}

func (mc *Collector) NewSensorLowerCritical(ch chan<- prometheus.Metric, m *Sensor) {
	if m.Thresholds.LowerCritical.Reading == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SensorLowerCritical,
		prometheus.GaugeValue,
		m.Thresholds.LowerCritical.Reading,
		m.Id,
	)
}

func (mc *Collector) NewSensorUpperCritical(ch chan<- prometheus.Metric, m *Sensor) {
	if m.Thresholds.UpperCritical.Reading == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.SensorUpperCritical,
		prometheus.GaugeValue,
		m.Thresholds.UpperCritical.Reading,
		m.Id,
	)
}

func (mc *Collector) NewPowerSupplyHealth(ch chan<- prometheus.Metric, health, id string) {
	value := health2value(health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.PowerSupplyHealth,
		prometheus.GaugeValue,
		float64(value),
		id,
		health,
	)
}

func (mc *Collector) NewPowerSupplyInputWatts(ch chan<- prometheus.Metric, value float64, id string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerSupplyInputWatts,
		prometheus.GaugeValue,
		value,
		id,
	)
}

func (mc *Collector) NewPowerSupplyInputVoltage(ch chan<- prometheus.Metric, value float64, id string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerSupplyInputVoltage,
		prometheus.GaugeValue,
		value,
		id,
	)
}

func (mc *Collector) NewPowerSupplyOutputWatts(ch chan<- prometheus.Metric, value float64, id string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerSupplyOutputWatts,
		prometheus.GaugeValue,
		value,
		id,
	)
}

func (mc *Collector) NewPowerSupplyCapacityWatts(ch chan<- prometheus.Metric, value float64, id string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerSupplyCapacityWatts,
		prometheus.GaugeValue,
		value,
		id,
	)
}

func (mc *Collector) NewPowerSupplyEfficiencyPercent(ch chan<- prometheus.Metric, value float64, id string) {
	if value == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.PowerSupplyEfficiencyPercent,
		prometheus.GaugeValue,
		value,
		id,
	)
}

func (mc *Collector) NewPowerControlConsumedWatts(ch chan<- prometheus.Metric, value float64, id, name string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerControlConsumedWatts,
		prometheus.GaugeValue,
		value,
		id,
		name,
	)
}

func (mc *Collector) NewPowerControlCapacityWatts(ch chan<- prometheus.Metric, value float64, id, name string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerControlCapacityWatts,
		prometheus.GaugeValue,
		value,
		id,
		name,
	)
}

func (mc *Collector) NewPowerControlMinConsumedWatts(ch chan<- prometheus.Metric, value float64, id, name string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerControlMinConsumedWatts,
		prometheus.GaugeValue,
		value,
		id,
		name,
	)
}

func (mc *Collector) NewPowerControlMaxConsumedWatts(ch chan<- prometheus.Metric, value float64, id, name string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerControlMaxConsumedWatts,
		prometheus.GaugeValue,
		value,
		id,
		name,
	)
}

func (mc *Collector) NewPowerControlAvgConsumedWatts(ch chan<- prometheus.Metric, value float64, id, name string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerControlAvgConsumedWatts,
		prometheus.GaugeValue,
		value,
		id,
		name,
	)
}

func (mc *Collector) NewPowerControlInterval(ch chan<- prometheus.Metric, interval float64, id, name string) {
	ch <- prometheus.MustNewConstMetric(
		mc.PowerControlInterval,
		prometheus.GaugeValue,
		interval,
		id,
		name,
	)
}

func (mc *Collector) NewEventLogEntry(ch chan<- prometheus.Metric, id string, message string, severity string, created time.Time) {
	ch <- prometheus.MustNewConstMetric(
		mc.EventLogEntry,
		prometheus.CounterValue,
		float64(created.Unix()),
		id,
		message,
		severity,
	)
}

func (mc *Collector) NewStorageInfo(ch chan<- prometheus.Metric, m *Storage) {
	ch <- prometheus.MustNewConstMetric(
		mc.StorageInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		m.Name,
	)
}

func (mc *Collector) NewStorageHealth(ch chan<- prometheus.Metric, m *Storage) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		m.Status.Health,
	)
}

func (mc *Collector) NewStorageDriveInfo(ch chan<- prometheus.Metric, parent string, m *StorageDrive) {
	var slot string

	if m.PhysicalLocation != nil {
		if m.PhysicalLocation.PartLocation != nil {
			slot = fmt.Sprint(m.PhysicalLocation.PartLocation.LocationOrdinalValue)
		}
	}

	ch <- prometheus.MustNewConstMetric(
		mc.StorageDriveInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		parent,
		m.Manufacturer,
		m.MediaType,
		m.Model,
		m.Name,
		m.Protocol,
		m.Revision,
		m.SerialNumber,
		slot,
	)
}

func (mc *Collector) NewStorageDriveHealth(ch chan<- prometheus.Metric, parent string, m *StorageDrive) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageDriveHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
		m.Status.Health,
	)
}

func (mc *Collector) NewStorageDriveCapacity(ch chan<- prometheus.Metric, parent string, m *StorageDrive) {
	if m.CapacityBytes == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageDriveCapacity,
		prometheus.GaugeValue,
		m.CapacityBytes,
		m.Id,
		parent,
	)
}

func (mc *Collector) NewStorageDriveLifeLeft(ch chan<- prometheus.Metric, parent string, m *StorageDrive) {
	if m.PredictedLifeLeft == nil {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageDriveLifeLeft,
		prometheus.GaugeValue,
		*m.PredictedLifeLeft,
		m.Id,
		parent,
	)
}

func (mc *Collector) NewStorageDriveIndicatorActive(ch chan<- prometheus.Metric, parent string, m *StorageDrive) {
	state := false
	value := 0

	if m.LocationIndicatorActive != nil {
		state = *m.LocationIndicatorActive
	} else if len(m.IndicatorLED) > 0 {
		state = (m.IndicatorLED != "Off")
	} else {
		return
	}

	if state {
		value = 1
	}

	ch <- prometheus.MustNewConstMetric(
		mc.StorageDriveIndicatorActive,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
	)
}

func (mc *Collector) NewStorageControllerInfo(ch chan<- prometheus.Metric, parent string, m *StorageController) {
	ch <- prometheus.MustNewConstMetric(
		mc.StorageControllerInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		parent,
		m.Manufacturer,
		m.Model,
		m.Name,
		m.FirmwareVersion,
	)
}

func (mc *Collector) NewStorageControllerSpeed(ch chan<- prometheus.Metric, parent string, m *StorageController) {
	if m.SpeedGbps == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageControllerSpeed,
		prometheus.GaugeValue,
		float64(1000*m.SpeedGbps),
		m.Id,
		parent,
	)
}

func (mc *Collector) NewStorageControllerHealth(ch chan<- prometheus.Metric, parent string, m *StorageController) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageControllerHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
		m.Status.Health,
	)
}

func (mc *Collector) NewStorageControllerCacheSize(ch chan<- prometheus.Metric, parent string, m *StorageController) {
	if m.CacheSummary.TotalCacheSizeMiB == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageControllerCacheSize,
		prometheus.GaugeValue,
		float64(1024*1024*m.CacheSummary.TotalCacheSizeMiB),
		m.Id,
		parent,
	)
}

func (mc *Collector) NewStorageControllerCacheHealth(ch chan<- prometheus.Metric, parent string, m *StorageController) {
	value := health2value(m.CacheSummary.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageControllerCacheHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
		m.CacheSummary.Status.Health,
	)
}

func (mc *Collector) NewStorageVolumeInfo(ch chan<- prometheus.Metric, parent string, m *StorageVolume) {
	ch <- prometheus.MustNewConstMetric(
		mc.StorageVolumeInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		parent,
		strings.TrimSpace(m.Name),
		m.VolumeType,
		m.RAIDType,
	)
}

func (mc *Collector) NewStorageVolumeHealth(ch chan<- prometheus.Metric, parent string, m *StorageVolume) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageVolumeHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
		m.Status.Health,
	)
}

func (mc *Collector) NewStorageVolumeMediaSpan(ch chan<- prometheus.Metric, parent string, m *StorageVolume) {
	value := m.MediaSpanCount
	if value == 0 {
		value = m.Links.DrivesCount
	}
	if value == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.StorageVolumeMediaSpan,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
	)
}

func (mc *Collector) NewStorageVolumeCapacity(ch chan<- prometheus.Metric, parent string, m *StorageVolume) {
	ch <- prometheus.MustNewConstMetric(
		mc.StorageVolumeCapacity,
		prometheus.GaugeValue,
		m.CapacityBytes,
		m.Id,
		parent,
	)
}

func (mc *Collector) NewMemoryModuleInfo(ch chan<- prometheus.Metric, m *Memory) {
	ch <- prometheus.MustNewConstMetric(
		mc.MemoryModuleInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		m.ErrorCorrection,
		m.Manufacturer,
		m.MemoryDeviceType,
		m.Name,
		m.SerialNumber,
		strings.TrimSpace(m.PartNumber),
		fmt.Sprint(m.RankCount),
	)
}

func (mc *Collector) NewMemoryModuleHealth(ch chan<- prometheus.Metric, m *Memory) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.MemoryModuleHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		m.Status.Health,
	)
}

func (mc *Collector) NewMemoryModuleCapacity(ch chan<- prometheus.Metric, m *Memory) {
	capacity := 1048576 * m.CapacityMiB
	if capacity == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.MemoryModuleCapacity,
		prometheus.GaugeValue,
		float64(capacity),
		m.Id,
	)
}

func (mc *Collector) NewMemoryModuleSpeed(ch chan<- prometheus.Metric, m *Memory) {
	if m.OperatingSpeedMhz == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.MemoryModuleSpeed,
		prometheus.GaugeValue,
		float64(m.OperatingSpeedMhz),
		m.Id,
	)
}

func (mc *Collector) NewNetworkAdapterInfo(ch chan<- prometheus.Metric, m *NetworkAdapter) {
	firmware := ""
	if len(m.Controllers) > 0 {
		firmware = m.Controllers[0].FirmwarePackageVersion
	}
	ch <- prometheus.MustNewConstMetric(
		mc.NetworkAdapterInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		m.Manufacturer,
		m.Model,
		m.SerialNumber,
		firmware,
	)
}

func (mc *Collector) NewNetworkAdapterHealth(ch chan<- prometheus.Metric, m *NetworkAdapter) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.NetworkAdapterHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		m.Status.Health,
	)
}

func (mc *Collector) NewNetworkPortHealth(ch chan<- prometheus.Metric, parent string, m *NetworkPort) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.NetworkPortHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
		m.Status.Health,
	)
}

func (mc *Collector) NewNetworkPortCurrentSpeed(ch chan<- prometheus.Metric, parent string, m *NetworkPort) {
	var speed float64

	if m.CurrentLinkSpeedMbps > 0 {
		speed = m.CurrentLinkSpeedMbps
	} else if m.CurrentSpeedGbps > 0 {
		speed = 1000 * m.CurrentSpeedGbps
	} else if len(m.SupportedLinkCapabilities) > 0 {
		if s := m.SupportedLinkCapabilities[0].LinkSpeedMbps; s > 0 {
			speed = s
		}
	}

	ch <- prometheus.MustNewConstMetric(
		mc.NetworkPortCurrentSpeed,
		prometheus.GaugeValue,
		speed,
		m.Id,
		parent,
	)
}

func (mc *Collector) NewNetworkPortMaxSpeed(ch chan<- prometheus.Metric, parent string, m *NetworkPort) {
	if m.MaxSpeedGbps == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.NetworkPortMaxSpeed,
		prometheus.GaugeValue,
		m.MaxSpeedGbps*1000,
		m.Id,
		parent,
	)
}

func (mc *Collector) NewNetworkPortLinkUp(ch chan<- prometheus.Metric, parent string, m *NetworkPort) {
	value := linkstatus2value(m.LinkStatus)
	ch <- prometheus.MustNewConstMetric(
		mc.NetworkPortLinkUp,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		parent,
		m.LinkStatus,
	)
}

func (mc *Collector) NewCpuInfo(ch chan<- prometheus.Metric, system string, m *Processor) {
	arch := m.InstructionSet
	if arch == "" {
		arch = m.ProcessorArchitecture
	}
	ch <- prometheus.MustNewConstMetric(
		mc.CpuInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		system,
		m.Socket.String(),
		cleanTrademarks(m.Manufacturer),
		cleanTrademarks(m.Model),
		arch.String(),
	)
}

func (mc *Collector) NewCpuVoltage(ch chan<- prometheus.Metric, system string, m *Processor) {
	value := -1.0
	if m.Oem.Dell != nil {
		volt, err := strconv.ParseFloat(m.Oem.Dell.DellProcessor.Volts, 64)
		if err != nil {
			return
		}
		value = volt
	} else if m.Oem.Hpe != nil {
		value = 0.1 * float64(m.Oem.Hpe.VoltageVoltsX10)
	}
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.CpuVoltage,
		prometheus.GaugeValue,
		value,
		m.Id,
		system,
	)
}

func (mc *Collector) NewCpuMaxSpeed(ch chan<- prometheus.Metric, system string, m *Processor) {
	if m.MaxSpeedMHz == nil {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.CpuMaxSpeed,
		prometheus.GaugeValue,
		float64(*m.MaxSpeedMHz),
		m.Id,
		system,
	)
}

func (mc *Collector) NewCpuCurrentSpeed(ch chan<- prometheus.Metric, system string, m *Processor) {
	value := -1
	if m.OperatingSpeedMHz != nil {
		value = *m.OperatingSpeedMHz
	} else if m.Oem.Lenovo != nil {
		value = m.Oem.Lenovo.CurrentClockSpeedMHz
	}
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.CpuCurrentSpeed,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		system,
	)
}

func (mc *Collector) NewCpuHealth(ch chan<- prometheus.Metric, system string, m *Processor) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.CpuHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		system,
		m.Status.Health,
	)
}

func (mc *Collector) NewCpuTotalCores(ch chan<- prometheus.Metric, system string, m *Processor) {
	ch <- prometheus.MustNewConstMetric(
		mc.CpuTotalCores,
		prometheus.GaugeValue,
		float64(m.TotalCores),
		m.Id,
		system,
	)
}

func (mc *Collector) NewCpuTotalThreads(ch chan<- prometheus.Metric, system string, m *Processor) {
	ch <- prometheus.MustNewConstMetric(
		mc.CpuTotalThreads,
		prometheus.GaugeValue,
		float64(m.TotalThreads),
		m.Id,
		system,
	)
}

func (mc *Collector) NewGpuInfo(ch chan<- prometheus.Metric, system string, m *Processor) {
	ch <- prometheus.MustNewConstMetric(
		mc.GpuInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		system,
		cleanTrademarks(m.Manufacturer),
		cleanTrademarks(m.Model),
		m.PartNumber,
		m.SerialNumber,
		m.FirmwareVersion,
	)
}

func (mc *Collector) NewGpuHealth(ch chan<- prometheus.Metric, system string, m *Processor) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.GpuHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		system,
		m.Status.Health,
	)
}

func (mc *Collector) NewGpuMaxSpeed(ch chan<- prometheus.Metric, system string, m *Processor) {
	if m.MaxSpeedMHz == nil {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.GpuMaxSpeed,
		prometheus.GaugeValue,
		float64(*m.MaxSpeedMHz),
		m.Id,
		system,
	)
}

func (mc *Collector) NewGpuCurrentSpeed(ch chan<- prometheus.Metric, system string, m *Processor) {
	if m.OperatingSpeedMHz == nil {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.GpuCurrentSpeed,
		prometheus.GaugeValue,
		float64(*m.OperatingSpeedMHz),
		m.Id,
		system,
	)
}

func (mc *Collector) NewGpuMemorySize(ch chan<- prometheus.Metric, system string, m *Processor) {
	if m.MemorySummary == nil {
		return
	}
	value := m.MemorySummary.TotalMemorySizeMiB
	if value == 0 {
		return
	} else {
		value = 1024 * 1024 * value
	}
	ch <- prometheus.MustNewConstMetric(
		mc.GpuMemorySize,
		prometheus.GaugeValue,
		value,
		m.Id,
		system,
	)
}

func (mc *Collector) NewDellBatteryRollupHealth(ch chan<- prometheus.Metric, m *DellSystem) {
	value := health2value(m.BatteryRollupStatus)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.DellBatteryRollupHealth,
		prometheus.GaugeValue,
		float64(value),
		m.BatteryRollupStatus,
	)
}

func (mc *Collector) NewDellEstimatedSystemAirflowCFM(ch chan<- prometheus.Metric, m *DellSystem) {
	value := m.EstimatedSystemAirflowCFM
	if value == 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.DellEstimatedSystemAirflowCFM,
		prometheus.GaugeValue,
		value,
	)
}

func (mc *Collector) NewDellControllerBatteryHealth(ch chan<- prometheus.Metric, m *Storage) {
	if m.Oem.Dell == nil {
		return
	}
	value := health2value(m.Oem.Dell.DellControllerBattery.PrimaryStatus)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.DellControllerBatteryHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Oem.Dell.DellControllerBattery.Id,
		m.Id,
		m.Oem.Dell.DellControllerBattery.Name,
		m.Oem.Dell.DellControllerBattery.PrimaryStatus,
	)
}

func (mc *Collector) NewDellManagerLicenseInfo(ch chan<- prometheus.Metric, m *DellLicense) {
	id := m.Id
	if id == "" {
		id = m.EntitlementID
	}
	ch <- prometheus.MustNewConstMetric(
		mc.DellManagerLicenseInfo,
		prometheus.UntypedValue,
		1.0,
		id,
		strings.TrimSpace(strings.Join(m.LicenseDescription, ", ")),
		m.LicenseType,
		m.LicensePrimaryStatus,
		strings.Join(m.AssignedDevices, ","),
	)
}

func (mc *Collector) NewManagerInfo(ch chan<- prometheus.Metric, m *ManagerResponse) {
	ch <- prometheus.MustNewConstMetric(
		mc.ManagerInfo,
		prometheus.UntypedValue,
		1.0,
		m.Id,
		m.ManagerType,
		m.Model,
		m.FirmwareVersion,
	)
}

func (mc *Collector) NewManagerHealth(ch chan<- prometheus.Metric, m *ManagerResponse) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.ManagerHealth,
		prometheus.GaugeValue,
		float64(value),
		m.Id,
		m.Status.Health,
	)
}

func (mc *Collector) NewManagerRemoteConsoleEnabled(ch chan<- prometheus.Metric, m *ManagerResponse) {
	if m.GraphicalConsole == nil {
		return
	}
	enabled := 0.0
	if m.GraphicalConsole.ServiceEnabled {
		enabled = 1.0
	}
	ch <- prometheus.MustNewConstMetric(
		mc.ManagerRemoteConsoleEnabled,
		prometheus.GaugeValue,
		enabled,
	)
}

func (mc *Collector) NewManagerRemoteConsoleMaxSessions(ch chan<- prometheus.Metric, m *ManagerResponse) {
	if m.GraphicalConsole == nil {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.ManagerRemoteConsoleMaxSessions,
		prometheus.GaugeValue,
		float64(m.GraphicalConsole.MaxConcurrentSessions),
	)
}

func (mc *Collector) NewManagerSwitchConnectionInfo(ch chan<- prometheus.Metric, id string, attr *DellAttributes) {
	if attr.Attributes.NICSwitchConnection == "" {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.ManagerSwitchConnectionInfo,
		prometheus.UntypedValue,
		1.0,
		id,
		attr.Attributes.NICSwitchConnection,
		attr.Attributes.NICSwitchPortConnection,
	)
}

func (mc *Collector) NewManagerEventLogEntry(ch chan<- prometheus.Metric, id string, message string, severity string, created time.Time) {
	ch <- prometheus.MustNewConstMetric(
		mc.ManagerEventLogEntry,
		prometheus.CounterValue,
		float64(created.Unix()),
		id,
		message,
		severity,
	)
}

func (mc *Collector) NewManagerEventLogEntryLatestId(ch chan<- prometheus.Metric, id uint64) {
	ch <- prometheus.MustNewConstMetric(
		mc.ManagerEventLogEntryLatestId,
		prometheus.GaugeValue,
		float64(id),
	)
}

func (mc *Collector) NewPduInfo(ch chan<- prometheus.Metric, id string, m *PowerDistribution) {
	ch <- prometheus.MustNewConstMetric(
		mc.PduInfo,
		prometheus.UntypedValue,
		1.0,
		id,
		m.FirmwareVersion,
		m.Manufacturer,
		m.Model,
		m.Name,
		m.SerialNumber,
		m.EquipmentType,
	)
}

func (mc *Collector) NewPduHealth(ch chan<- prometheus.Metric, id string, m *PowerDistribution) {
	value := health2value(m.Status.Health)
	if value < 0 {
		return
	}
	ch <- prometheus.MustNewConstMetric(
		mc.PduHealth,
		prometheus.GaugeValue,
		float64(value),
		id,
		m.Status.Health,
	)
}

func (mc *Collector) NewPduPowerWatts(ch chan<- prometheus.Metric, id string, m *PowerDistributionMetrics) {
	ch <- prometheus.MustNewConstMetric(
		mc.PduPowerWatts,
		prometheus.GaugeValue,
		float64(m.PowerWatts.Reading),
		id,
	)
}

func (mc *Collector) NewPduPowerApparentVA(ch chan<- prometheus.Metric, id string, m *PowerDistributionMetrics) {
	ch <- prometheus.MustNewConstMetric(
		mc.PduPowerApparentVA,
		prometheus.GaugeValue,
		float64(m.PowerWatts.ApparentVA),
		id,
	)
}

func (mc *Collector) NewPduPowerFactor(ch chan<- prometheus.Metric, id string, m *PowerDistributionMetrics) {
	ch <- prometheus.MustNewConstMetric(
		mc.PduPowerFactor,
		prometheus.GaugeValue,
		float64(m.PowerWatts.PowerFactor),
		id,
	)
}

func (mc *Collector) NewPduEnergyKWh(ch chan<- prometheus.Metric, id string, m *PowerDistributionMetrics) {
	ch <- prometheus.MustNewConstMetric(
		mc.PduEnergyKWh,
		prometheus.GaugeValue,
		float64(m.EnergykWh.Reading),
		id,
	)
}
