package collector

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mrlhansen/idrac_exporter/internal/config"
)

// gpuBMC serves a machine with its CPU in Systems/1. With baseboard set, the
// GPUs are in a system of their own, Systems/NV. Otherwise they are in
// Systems/1 next to the CPU.
type gpuBMC struct {
	baseboard bool
	expand    bool           // advertise support for $expand
	fail      map[string]int // requests to fail, and how many times
	mu        sync.Mutex
	hits      map[string]int
}

func newGpuBMC(baseboard, expand bool) *gpuBMC {
	return &gpuBMC{baseboard: baseboard, expand: expand, fail: map[string]int{}, hits: map[string]int{}}
}

func (b *gpuBMC) count(path string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.hits[path]
}

func odata(path string) map[string]any {
	return map[string]any{"@odata.id": path}
}

func (b *gpuBMC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Path
	if len(r.URL.RawQuery) > 0 {
		key += "?" + r.URL.RawQuery
	}

	b.mu.Lock()
	b.hits[key]++
	fail := b.fail[key] > 0
	if fail {
		b.fail[key]--
	}
	b.mu.Unlock()

	if fail {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	system := "/redfish/v1/Systems/1"
	if b.baseboard {
		system = "/redfish/v1/Systems/NV"
	}

	processor := func(id, kind, health, state string) map[string]any {
		status := map[string]any{"State": state}
		if len(health) > 0 {
			status["Health"] = health
		}
		return map[string]any{
			"@odata.id":     system + "/Processors/" + id,
			"Id":            id,
			"ProcessorType": kind,
			"Manufacturer":  "NVIDIA",
			"Model":         "B300",
			"PartNumber":    "PN-" + id,
			"SerialNumber":  "SN-" + id,
			"Status":        status,
		}
	}

	cpu := map[string]any{
		"@odata.id":     "/redfish/v1/Systems/1/Processors/CPU0",
		"Id":            "CPU0",
		"ProcessorType": "CPU",
		"Status":        map[string]any{"Health": "OK", "State": "Enabled"},
	}

	gpus := []map[string]any{
		processor("GPU0", "GPU", "OK", "Enabled"),
		processor("GPU1", "GPU", "Critical", "Enabled"),
		processor("GPU2", "GPU", "", "Absent"),
		processor("GPU3", "GPU", "OK", "UnavailableOffline"),
		processor("FPGA0", "FPGA", "OK", "Enabled"),
	}

	resources := map[string]any{
		cpu["@odata.id"].(string): cpu,
	}
	for _, g := range gpus {
		resources[g["@odata.id"].(string)] = g
	}

	members := map[string][]map[string]any{
		"/redfish/v1/Systems/1/Processors": {cpu},
	}
	if b.baseboard {
		members["/redfish/v1/Systems/NV/Processors"] = gpus
	} else {
		members["/redfish/v1/Systems/1/Processors"] = append([]map[string]any{cpu}, gpus...)
	}

	var body any
	switch r.URL.Path {
	case "/redfish/v1":
		root := map[string]any{
			"Systems": odata("/redfish/v1/Systems"),
			"Chassis": odata("/redfish/v1/Chassis"),
		}
		if b.expand {
			root["ProtocolFeaturesSupported"] = map[string]any{"ExpandQuery": map[string]any{"Levels": true}}
		}
		body = root
	case "/redfish/v1/Systems":
		systems := []any{odata("/redfish/v1/Systems/1")}
		if b.baseboard {
			systems = append(systems, odata("/redfish/v1/Systems/NV"))
		}
		body = map[string]any{"Members": systems}
	case "/redfish/v1/Systems/1":
		body = map[string]any{"Id": "1", "Processors": odata("/redfish/v1/Systems/1/Processors")}
	case "/redfish/v1/Systems/NV":
		if !b.baseboard {
			http.NotFound(w, r)
			return
		}
		body = map[string]any{"Id": "NV", "Processors": odata("/redfish/v1/Systems/NV/Processors")}
	case "/redfish/v1/Chassis":
		body = map[string]any{"Members": []any{odata("/redfish/v1/Chassis/1")}}
	case "/redfish/v1/Chassis/1":
		body = map[string]any{"Id": "1"}
	default:
		if m, ok := members[r.URL.Path]; ok {
			if b.expand && strings.Contains(r.URL.RawQuery, "$expand") {
				body = map[string]any{"Members": m}
			} else {
				links := []any{}
				for _, p := range m {
					links = append(links, odata(p["@odata.id"].(string)))
				}
				body = map[string]any{"Members": links}
			}
		} else if res, ok := resources[r.URL.Path]; ok {
			body = res
		} else {
			http.NotFound(w, r)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(body)
}

func newGpuCollector(t *testing.T, bmc *gpuBMC, gpu bool) *Collector {
	t.Helper()
	srv := httptest.NewServer(bmc)
	t.Cleanup(srv.Close)

	config.Config = &config.RootConfig{Concurrency: 1, Timeout: 5, MetricsPrefix: "idrac"}
	auth := &config.AuthConfig{Username: "u", Password: "p", Scheme: "http", BasicAuth: true}
	auth.Metrics.Processors.Enabled = true
	auth.Metrics.Processors.Gpu = gpu

	client := NewClient(strings.TrimPrefix(srv.URL, "http://"), auth)
	if client == nil {
		t.Fatal("client was not created")
	}
	collector := NewCollector()
	collector.client = client
	return collector
}

// scrape returns the GPU series and the scrape error counter, and checks
// that the CPU is still reported.
func scrape(t *testing.T, c *Collector) []string {
	t.Helper()
	out, err := c.Gather()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `idrac_cpu_health{id="CPU0",status="OK"} 0`) {
		t.Error("CPU0 is missing")
	}
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "idrac_gpu_") || strings.HasPrefix(l, "idrac_exporter_scrape_errors_total") {
			lines = append(lines, l)
		}
	}
	return lines
}

// The series for GPU0 and GPU1 in the given system. GPU2 is absent, GPU3 is
// offline and FPGA0 is not a GPU, so none of them is reported.
func expected(system, errors string) []string {
	s := `system_id="` + system + `"`
	return []string{
		"idrac_exporter_scrape_errors_total " + errors,
		`idrac_gpu_health{id="GPU0",status="OK",` + s + `} 0`,
		`idrac_gpu_health{id="GPU1",status="Critical",` + s + `} 2`,
		`idrac_gpu_info{id="GPU0",manufacturer="NVIDIA",model="B300",part_number="PN-GPU0",serial="SN-GPU0",` + s + `} 1`,
		`idrac_gpu_info{id="GPU1",manufacturer="NVIDIA",model="B300",part_number="PN-GPU1",serial="SN-GPU1",` + s + `} 1`,
	}
}

func check(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestGpusOnBaseboardWithExpand(t *testing.T) {
	bmc := newGpuBMC(true, true)
	c := newGpuCollector(t, bmc, true)
	check(t, scrape(t, c), expected("NV", "0"))
	check(t, scrape(t, c), expected("NV", "0"))

	if n := bmc.count("/redfish/v1/Systems/NV/Processors?$expand=.($levels=1)"); n != 2 {
		t.Errorf("expanded read made %d times, want once per scrape", n)
	}
	if n := bmc.count("/redfish/v1/Systems/NV/Processors/GPU0"); n != 0 {
		t.Errorf("GPU0 read %d times, want 0 with $expand", n)
	}
	if n := bmc.count("/redfish/v1/Systems/NV"); n != 1 {
		t.Errorf("Systems/NV read %d times, want only on the first scrape", n)
	}
}

func TestGpusOnBaseboardWithoutExpand(t *testing.T) {
	bmc := newGpuBMC(true, false)
	c := newGpuCollector(t, bmc, true)
	check(t, scrape(t, c), expected("NV", "0"))

	if n := bmc.count("/redfish/v1/Systems/NV/Processors?$expand=.($levels=1)"); n != 0 {
		t.Errorf("expanded read made %d times without support", n)
	}
	if n := bmc.count("/redfish/v1/Systems/NV/Processors/GPU0"); n != 1 {
		t.Errorf("GPU0 read %d times, want 1", n)
	}
}

func TestGpusOnBaseboardExpandFails(t *testing.T) {
	bmc := newGpuBMC(true, true)
	bmc.fail["/redfish/v1/Systems/NV/Processors?$expand=.($levels=1)"] = 1
	c := newGpuCollector(t, bmc, true)
	check(t, scrape(t, c), expected("NV", "0"))

	if n := bmc.count("/redfish/v1/Systems/NV/Processors"); n != 1 {
		t.Errorf("plain read made %d times, want 1 after the expanded read failed", n)
	}
}

func TestGpusNextToCpus(t *testing.T) {
	bmc := newGpuBMC(false, true)
	c := newGpuCollector(t, bmc, true)
	check(t, scrape(t, c), expected("1", "0"))

	if n := bmc.count("/redfish/v1/Systems/1/Processors"); n != 1 {
		t.Errorf("Systems/1/Processors read %d times, want 1 for CPUs and GPUs", n)
	}
}

func TestGpusDisabled(t *testing.T) {
	for _, baseboard := range []bool{true, false} {
		bmc := newGpuBMC(baseboard, true)
		c := newGpuCollector(t, bmc, false)
		check(t, scrape(t, c), []string{"idrac_exporter_scrape_errors_total 0"})

		if n := bmc.count("/redfish/v1/Systems/NV"); n != 0 {
			t.Errorf("Systems/NV read %d times with gpu disabled", n)
		}
	}
}

func TestGpuBaseboardReadFails(t *testing.T) {
	bmc := newGpuBMC(true, true)
	bmc.fail["/redfish/v1/Systems/NV"] = 1
	c := newGpuCollector(t, bmc, true)

	// The failed read counts as an error, and is tried again on the next scrape
	check(t, scrape(t, c), []string{"idrac_exporter_scrape_errors_total 1"})
	check(t, scrape(t, c), expected("NV", "1"))
}
