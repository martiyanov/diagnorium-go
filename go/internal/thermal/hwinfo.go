package thermal

import (
	"encoding/csv"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

// ParseHWiNFO reads the sensor CSV log produced by HWiNFO (Sensors -> Logging,
// CSV format). It picks the CPU Package temperature, CPU total usage, core
// clock and package power by column name, or GPU temperature/load/clock/power
// for kind="gpu". Header names vary by HWiNFO version and hardware; missing
// optional columns are left nil. Phases are inferred from load: before the
// first >=70% sample is idle, from first to last >=70% sample is load, after
// that is cooldown.
func ParseHWiNFO(data []byte, kind string, limit float64) (Profile, error) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	if strings.TrimSpace(text) == "" {
		return Profile{}, errors.New("пустой CSV")
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "cpu"
	}
	if kind != "cpu" && kind != "gpu" {
		return Profile{}, errors.New("kind должен быть cpu или gpu")
	}
	delim := ','
	if first := strings.SplitN(text, "\n", 2)[0]; strings.Count(first, ";") > strings.Count(first, ",") {
		delim = ';'
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	var rows [][]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Profile{}, fmtCSVError(err)
		}
		rows = append(rows, rec)
	}
	if len(rows) < 3 {
		return Profile{}, errors.New("в CSV слишком мало строк для теплового профиля")
	}
	headerIdx := 0
	for i := 0; i < len(rows) && i < 12; i++ {
		h := strings.ToLower(strings.Join(rows[i], "|"))
		if strings.Contains(h, "°c") || strings.Contains(h, "[c]") || strings.Contains(h, "date") || strings.Contains(h, "time") {
			headerIdx = i
			break
		}
	}
	headers := rows[headerIdx]
	norm := make([]string, len(headers))
	for i, h := range headers {
		norm[i] = strings.ToLower(strings.TrimSpace(h))
	}
	tempCol := findColumn(norm, kind, "temp")
	if tempCol < 0 {
		return Profile{}, errors.New("не найдена колонка температуры (нужны названия вида «CPU Package [°C]» или «GPU Temperature [°C]»)")
	}
	loadCol := findColumn(norm, kind, "load")
	if loadCol < 0 {
		return Profile{}, errors.New("не найдена колонка загрузки (нужны «CPU Total Usage [%]» или «GPU Core Load [%]»)")
	}
	freqCol := findColumn(norm, kind, "freq")
	powerCol := findColumn(norm, kind, "power")
	hotspotCol := -1
	if kind == "gpu" {
		hotspotCol = colByKeywords(norm, [][]string{{"gpu hotspot", "°c"}, {"gpu hot spot", "°c"}, {"gpu hotspot", "[°c]"}}, []string{"memory", "vram"})
	}

	p := Profile{ID: "hwinfo", Title: "HWiNFO — " + strings.ToUpper(kind), Kind: kind, LimitC: limit}
	if p.LimitC <= 0 {
		if c := colByKeywords(norm, [][]string{{"tjmax", "°c"}, {"tj max", "°c"}, {"tjunction", "°c"}, {"temperature limit", "°c"}}, nil); c >= 0 {
			for _, row := range rows[headerIdx+1:] {
				if c < len(row) {
					if v, ok := parseNumber(row[c]); ok && v > 40 && v < 130 {
						p.LimitC = v
						break
					}
				}
			}
		}
	}
	for _, row := range rows[headerIdx+1:] {
		if tempCol >= len(row) || loadCol >= len(row) {
			continue
		}
		temp, ok := parseNumber(row[tempCol])
		if !ok || temp <= 0 || temp > 150 {
			continue
		}
		load, ok := parseNumber(row[loadCol])
		if !ok {
			continue
		}
		s := Sample{Second: len(p.Samples), LoadPct: clamp(load, 0, 100), TempC: temp}
		if freqCol >= 0 && freqCol < len(row) {
			if v, ok := parseNumber(row[freqCol]); ok && v > 0 {
				s.FreqMHz = &v
			}
		}
		if powerCol >= 0 && powerCol < len(row) {
			if v, ok := parseNumber(row[powerCol]); ok && v >= 0 {
				s.PowerW = &v
			}
		}
		if hotspotCol >= 0 && hotspotCol < len(row) {
			if v, ok := parseNumber(row[hotspotCol]); ok && v > 0 {
				s.HotspotC = &v
			}
		}
		p.Samples = append(p.Samples, s)
	}
	if len(p.Samples) == 0 {
		return Profile{}, errors.New("в CSV нет строк с числовой температурой и загрузкой")
	}
	firstHigh, lastHigh := -1, -1
	for i := range p.Samples {
		if p.Samples[i].LoadPct >= 70 {
			if firstHigh < 0 {
				firstHigh = i
			}
			lastHigh = i
		}
	}
	for i := range p.Samples {
		switch {
		case firstHigh < 0 || i < firstHigh:
			p.Samples[i].Phase = "idle"
		case i <= lastHigh:
			p.Samples[i].Phase = "load"
		default:
			p.Samples[i].Phase = "cooldown"
		}
	}
	return p, nil
}

func fmtCSVError(err error) error {
	return errors.New("не удалось разобрать CSV: " + err.Error())
}

func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if s == "" || strings.EqualFold(s, "n/a") || s == "---" {
		return 0, false
	}
	s = strings.ReplaceAll(s, " ", "")
	if strings.Contains(s, ",") && !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func findColumn(norm []string, kind, role string) int {
	var groups [][]string
	if kind == "gpu" {
		switch role {
		case "temp":
			groups = [][]string{{"gpu temperature", "°c"}, {"gpu temp", "°c"}, {"gpu", "°c"}}
		case "load":
			groups = [][]string{{"gpu core load", "%"}, {"gpu utilization", "%"}, {"gpu usage", "%"}, {"gpu", "%"}}
		case "freq":
			groups = [][]string{{"gpu core clock", "mhz"}, {"gpu clock", "mhz"}, {"gpu", "mhz"}}
		case "power":
			groups = [][]string{{"gpu chip power", "w"}, {"gpu power", "w"}, {"gpu", "w"}}
		}
	} else {
		switch role {
		case "temp":
			groups = [][]string{{"cpu package", "°c"}, {"cpu (tctl", "°c"}, {"cpu die", "°c"}, {"cpu core", "°c"}, {"cpu", "°c"}}
		case "load":
			groups = [][]string{{"cpu total usage", "%"}, {"total cpu usage", "%"}, {"cpu usage", "%"}, {"cpu", "%"}}
		case "freq":
			groups = [][]string{{"core #1 clock", "mhz"}, {"cpu core #1 clock", "mhz"}, {"cpu clock", "mhz"}, {"cpu", "mhz"}}
		case "power":
			groups = [][]string{{"cpu package power", "w"}, {"cpu package", "w"}, {"cpu", "w"}}
		}
	}
	exclude := []string{"drive", "hdd", "ssd", "nvme", "memory", "vram", "dimm"}
	if kind == "gpu" && role == "temp" {
		exclude = append(exclude, "hotspot", "hot spot", "memory", "vram")
	}
	return colByKeywords(norm, groups, exclude)
}

func colByKeywords(norm []string, groups [][]string, exclude []string) int {
	for _, group := range groups {
		for i, h := range norm {
			ok := true
			for _, need := range group {
				if !strings.Contains(h, need) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			for _, bad := range exclude {
				if strings.Contains(h, bad) {
					ok = false
					break
				}
			}
			if ok {
				return i
			}
		}
	}
	return -1
}
