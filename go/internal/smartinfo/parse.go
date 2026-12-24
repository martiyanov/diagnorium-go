package smartinfo

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	// A disk header looks like " (01) SAMSUNG MZVLB256HAHQ-000L7" and is
	// surrounded by dashed rules in the /Copy output.
	diskHeaderRE = regexp.MustCompile(`^\((\d+)\)\s*(.*)$`)
	// Attribute IDs are printed with %02X; one digit is accepted as a
	// tolerant fallback and padded to two.
	attributeIDRE = regexp.MustCompile(`^[0-9A-Fa-f]{1,2}$`)

	lifePercentRE = regexp.MustCompile(`[（(]\s*([0-9]{1,3})\s*%\s*[)）]`)
	tempCelsiusRE = regexp.MustCompile(`(?i)(-?[0-9]+(?:[.,][0-9]+)?)\s*°?\s*C\b`)
	tempFahrRE    = regexp.MustCompile(`(?i)(-?[0-9]+(?:[.,][0-9]+)?)\s*°?\s*F\b`)
	// leadingFloatRE is the fallback for a bare temperature or a host counter
	// printed without a unit.
	leadingFloatRE = regexp.MustCompile(`^\s*(-?[0-9]+(?:[.,][0-9]+)?)`)
	// leadingUintRE reads the leading integer of "Power On Hours"/"Power On
	// Count" values such as "5983 hours", "66 count" or "15 ч".
	leadingUintRE = regexp.MustCompile(`^\s*([0-9]+)`)
	// sizeRE matches the leading size of "500.1 GB (8.4/…)" or "128 MB (…)".
	sizeRE = regexp.MustCompile(`(?i)^\s*([0-9]+(?:[.,][0-9]+)?)\s*([KMGTP]?B)\b`)
	// versionRE extracts "9.9.2" from the CrystalDiskInfo banner.
	versionRE = regexp.MustCompile(`(?i)crystaldiskinfo\s+v?([0-9]+(?:\.[0-9A-Za-z]+)*)`)
)

// ParseReport parses a CrystalDiskInfo text report and returns its optional
// header metadata plus one Disk per disk entry.
//
// The input bound, encoding rules, HTML rejection and error values are the
// same as for Parse. On error the returned Report is zero.
func ParseReport(data []byte) (Report, error) {
	if len(data) > MaxInputBytes {
		return Report{}, fmt.Errorf("%w: %d bytes (limit %d)", ErrTooLarge, len(data), MaxInputBytes)
	}
	text := decodeText(data)
	if strings.TrimSpace(text) == "" {
		return Report{}, ErrEmpty
	}
	if looksLikeHTML(text) {
		return Report{}, ErrHTML
	}
	return parseText(text)
}

// looksLikeHTML reports whether the beginning of text looks like HTML/XML
// markup. A CrystalDiskInfo report starts with a rule or the product banner,
// never with a tag, so seeing a tag at the start (or an HTML root element near
// the start) is enough to reject it.
func looksLikeHTML(text string) bool {
	const sniff = 8192
	head := text
	if len(head) > sniff {
		head = head[:sniff]
	}
	lower := strings.ToLower(head)
	trimmed := strings.TrimSpace(lower)
	if trimmed == "" {
		return false
	}
	for _, prefix := range []string{"<!doctype html", "<html", "<head", "<body", "<!--"} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	if strings.Contains(lower, "<!doctype html") || strings.Contains(lower, "<html") || strings.Contains(lower, "<body") {
		return true
	}
	if trimmed[0] == '<' && len(trimmed) > 1 {
		c := trimmed[1]
		if c == '!' || c == '?' || c == '/' || (c >= 'a' && c <= 'z') {
			return true
		}
	}
	return false
}

type section int

const (
	sectionFields section = iota
	sectionSmart
	sectionOther
)

type block struct {
	number      int
	headerModel string
	lines       []string
}

type blockStart struct {
	line   int
	number int
	model  string
}

// parseText does the actual work once the input is decoded and validated.
// It returns ErrNoDisks when no disk entry can be recognised.
func parseText(text string) (Report, error) {
	lines := splitLines(text)

	starts := findHeaderBlocks(lines)
	blocks := make([]block, 0, len(starts))
	metaEnd := 0
	if len(starts) > 0 {
		metaEnd = starts[0].line
		for i, st := range starts {
			end := len(lines)
			if i+1 < len(starts) {
				end = starts[i+1].line
			}
			// The range starts after the "(NN) MODEL" header; it may still
			// contain the next block's separator line, which parseBlock skips.
			blocks = append(blocks, block{number: st.number, headerModel: st.model, lines: lines[st.line+1 : end]})
		}
	} else {
		// Tolerate compact exports or hand-made excerpts without the
		// "(NN) MODEL" rule-bounded headers: fall back to splitting on the
		// "Model :" label. Numbers are then assigned sequentially.
		modelLines := findModelStarts(lines)
		if len(modelLines) == 0 {
			return Report{}, ErrNoDisks
		}
		metaEnd = modelLines[0]
		for i, at := range modelLines {
			end := len(lines)
			if i+1 < len(modelLines) {
				end = modelLines[i+1]
			}
			blocks = append(blocks, block{number: i + 1, lines: lines[at:end]})
		}
	}

	rep := parseMetadata(lines[:metaEnd])
	rep.Disks = make([]Disk, 0, len(blocks))
	for _, b := range blocks {
		rep.Disks = append(rep.Disks, parseBlock(b))
	}
	if len(rep.Disks) == 0 {
		return Report{}, ErrNoDisks
	}
	return rep, nil
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

// findHeaderBlocks locates rule-bounded "(NN) MODEL" headers. Disk List
// entries look similar but have no surrounding rule, so they are not mistaken
// for block headers.
func findHeaderBlocks(lines []string) []blockStart {
	prev := make([]int, len(lines))
	last := -1
	for i := range lines {
		prev[i] = last
		if strings.TrimSpace(lines[i]) != "" {
			last = i
		}
	}
	next := make([]int, len(lines))
	after := -1
	for i := len(lines) - 1; i >= 0; i-- {
		next[i] = after
		if strings.TrimSpace(lines[i]) != "" {
			after = i
		}
	}

	var out []blockStart
	for i, raw := range lines {
		t := strings.TrimSpace(raw)
		if !strings.HasPrefix(t, "(") {
			continue
		}
		m := diskHeaderRE.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		p, n := prev[i], next[i]
		if p < 0 || n < 0 || !isRule(lines[p]) || !isRule(lines[n]) {
			continue
		}
		num, err := strconv.Atoi(m[1])
		if err != nil || num <= 0 {
			continue
		}
		out = append(out, blockStart{line: i, number: num, model: strings.TrimSpace(m[2])})
	}
	return out
}

// findModelStarts returns the line indexes of top-level "Model :" fields. It
// is used only when the report has no rule-bounded "(NN) MODEL" headers.
func findModelStarts(lines []string) []int {
	var out []int
	for i, raw := range lines {
		key, _, ok := splitField(strings.TrimSpace(raw))
		if ok && lookupField(key) == fieldModel {
			out = append(out, i)
		}
	}
	return out
}

func parseMetadata(lines []string) Report {
	var rep Report
	for _, raw := range lines {
		t := strings.TrimSpace(raw)
		if t == "" || isRule(t) || strings.HasPrefix(t, "--") {
			continue
		}
		if rep.Product == "" && strings.Contains(strings.ToLower(t), "crystaldiskinfo") {
			rep.Product = t
			if m := versionRE.FindStringSubmatch(t); m != nil {
				rep.Version = m[1]
			}
			continue
		}
		key, val, ok := splitField(t)
		if !ok {
			continue
		}
		switch normalizeKey(key) {
		case "os", "ос", "операционная система":
			if rep.OS == "" {
				rep.OS = cleanText(val)
			}
		case "date", "дата", "дата и время":
			if rep.Date == "" {
				rep.Date = strings.TrimSpace(val)
			}
		}
	}
	return rep
}

func parseBlock(b block) Disk {
	d := Disk{
		Number: b.number,
		Model:  b.headerModel,
		Health: HealthUnknown,
	}
	sec := sectionFields

	for _, raw := range b.lines {
		t := strings.TrimSpace(raw)
		if t == "" || isRule(t) {
			continue
		}
		if strings.HasPrefix(t, "--") {
			if headingIsSmart(t) {
				sec = sectionSmart
			} else {
				sec = sectionOther
			}
			continue
		}
		switch sec {
		case sectionSmart:
			if isAttributeHeader(t) {
				continue
			}
			if a, ok := parseAttribute(t); ok {
				d.Attributes = append(d.Attributes, a)
			}
		case sectionOther:
			// IDENTIFY_DEVICE, SMART_* raw dumps and other sections are not
			// disk fields or attribute rows.
		default:
			// A table column header without a preceding "-- S.M.A.R.T." line
			// still switches us into attribute parsing.
			if isAttributeHeader(t) {
				sec = sectionSmart
				continue
			}
			key, val, ok := splitField(t)
			if !ok {
				continue
			}
			applyField(&d, lookupField(key), val)
		}
	}
	return d
}

// isRule reports whether s is a horizontal rule made of dashes or equals
// signs. CrystalDiskInfo separates disk headers with 76 dashes.
func isRule(s string) bool {
	t := strings.TrimSpace(s)
	if len(t) < 5 {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != '-' && t[i] != '=' {
			return false
		}
	}
	return true
}

// headingIsSmart reports whether a "-- ... --" section heading introduces the
// human-readable S.M.A.R.T. table (as opposed to SMART_NVME, SMART_READ_DATA,
// SMART_READ_THRESHOLD, IDENTIFY_DEVICE or another dump section).
func headingIsSmart(t string) bool {
	body := strings.Trim(t, "-\t ")
	norm := strings.ToLower(body)
	norm = strings.NewReplacer(".", "", " ", "", "_", "", "\t", "").Replace(norm)
	switch norm {
	case "smart", "smartinfo", "smartattributes", "smartattribute":
		return true
	}
	return false
}

// isAttributeHeader recognises the S.M.A.R.T. table column header in English
// and Russian.
func isAttributeHeader(t string) bool {
	low := strings.ToLower(strings.TrimSpace(t))
	fields := strings.Fields(low)
	if len(fields) == 0 || fields[0] != "id" {
		return false
	}
	for _, marker := range []string{"attribute", "атрибут", "raw", "значени"} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}

// splitField splits "Label : value" at the first colon. Labels are short and
// values may contain colons (a time in "Date :", "C: D:" in "Drive Letter").
func splitField(line string) (key, value string, ok bool) {
	i := strings.IndexByte(line, ':')
	if i <= 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:i])
	if key == "" || len(key) > 96 {
		return "", "", false
	}
	return key, strings.TrimSpace(line[i+1:]), true
}

type field int

const (
	fieldUnknown field = iota
	fieldModel
	fieldFirmware
	fieldSerial
	fieldCapacity
	fieldInterface
	fieldPowerOnHours
	fieldPowerOnCount
	fieldHostReads
	fieldHostWrites
	fieldTemperature
	fieldHealth
)

var fieldAliases = buildAliases(map[field][]string{
	fieldModel: {
		"model", "model name", "drive model", "device model", "model number",
		"модель", "модель диска", "название", "название диска", "имя диска",
	},
	fieldFirmware: {
		"firmware", "firmware version", "firmware revision", "fw", "fw version",
		"прошивка", "версия прошивки",
	},
	fieldSerial: {
		"serial number", "serial", "serial no", "serial no.", "s/n",
		"серийный номер", "серийный №", "серийник",
	},
	fieldCapacity: {
		"disk size", "capacity", "total capacity", "total size",
		"размер диска", "объем диска", "объём диска", "емкость", "ёмкость",
		"емкость диска", "ёмкость диска", "объем", "объём",
	},
	fieldInterface: {
		"interface", "bus", "bus type", "интерфейс", "тип интерфейса",
	},
	fieldPowerOnHours: {
		"power on hours", "power on time", "poh", "hours on",
		"общее время работы", "время работы", "наработка", "наработка в часах",
		"часы работы", "часов наработки",
	},
	fieldPowerOnCount: {
		"power on count", "power cycles", "power cycle count", "start count",
		"число включений", "количество включений", "число запусков", "количество запусков",
	},
	fieldHostReads: {
		"host reads", "host read", "total host reads",
		"всего хост чтений", "хост чтения", "хост чтение", "чтение хоста",
		"прочитано хостом",
	},
	fieldHostWrites: {
		"host writes", "host write", "total host writes",
		"всего хост записей", "хост записи", "хост запись", "запись хоста",
		"записано хостом",
	},
	fieldTemperature: {
		"temperature", "temp", "drive temperature", "temperature c",
		"температура", "температура диска",
	},
	fieldHealth: {
		"health status", "health", "status", "state", "drive health",
		"техсостояние", "техническое состояние", "состояние", "состояние здоровья",
		"статус", "здоровье",
	},
})

func buildAliases(src map[field][]string) map[string]field {
	m := make(map[string]field)
	for f, names := range src {
		for _, n := range names {
			m[normalizeKey(n)] = f
		}
	}
	return m
}

// normalizeKey makes label lookup tolerant of case, Russian ё/е spelling,
// hyphen/underscore/no-break-space differences and repeated whitespace.
func normalizeKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "ё", "е")
	s = strings.NewReplacer("-", " ", "_", " ", "\u00a0", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func lookupField(key string) field {
	return fieldAliases[normalizeKey(key)]
}

// cleanText returns v without surrounding whitespace and maps the printed
// "no value" markers to the empty string. A serial masked as "****" is also
// treated as absent.
func cleanText(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.Trim(v, "*") == "" {
		return ""
	}
	switch strings.ToLower(v) {
	case "unknown", "неизвестно", "n/a", "na", "none", "null",
		"----", "---", "--", "-", "нет данных", "не определено":
		return ""
	}
	return v
}

func applyField(d *Disk, f field, val string) {
	switch f {
	case fieldModel:
		if v := cleanText(val); v != "" {
			d.Model = v
		}
	case fieldFirmware:
		d.Firmware = cleanText(val)
	case fieldSerial:
		d.Serial = cleanText(val)
	case fieldCapacity:
		d.Capacity = cleanText(val)
		if gb, ok := parseSizeGB(val, false); ok {
			d.CapacityGB = &gb
		}
	case fieldInterface:
		d.Interface = cleanText(val)
	case fieldPowerOnHours:
		d.PowerOnHours = parseCount(val)
	case fieldPowerOnCount:
		d.PowerOnCount = parseCount(val)
	case fieldHostReads:
		d.HostReadsGB = parseHostGB(val)
	case fieldHostWrites:
		d.HostWritesGB = parseHostGB(val)
	case fieldTemperature:
		d.TemperatureC = parseTemperatureC(val)
	case fieldHealth:
		d.HealthRaw = strings.TrimSpace(val)
		d.Health, d.LifePercent = parseHealth(val)
	}
}

// parseHealth normalises the health wording and extracts the optional
// remaining-life percentage printed as "(98 %)".
func parseHealth(v string) (Health, *int) {
	life := parseLifePercent(v)

	word := v
	if i := strings.IndexAny(word, "([（"); i >= 0 {
		word = word[:i]
	}
	word = strings.TrimSpace(word)
	word = strings.Trim(word, "!.:;,-—– ")
	word = strings.ToLower(word)
	word = strings.Join(strings.Fields(word), " ")

	switch word {
	case "good", "healthy", "ok", "хорошо", "норма", "нормально", "исправно":
		return HealthGood, life
	case "caution", "warning", "warn", "attention", "внимание", "тревога", "осторожно", "предупреждение":
		return HealthWarning, life
	case "bad", "critical", "fail", "failed", "failing", "плохо", "критично", "критическое", "авария":
		return HealthBad, life
	default:
		return HealthUnknown, life
	}
}

func parseLifePercent(v string) *int {
	m := lifePercentRE.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 0 || n > 100 {
		return nil
	}
	return &n
}

// parseCount reads the leading integer of a Power On Hours / Power On Count
// value ("5983 hours", "66 count", "15 ч", "0 hours"). It returns nil for
// "Unknown", localized placeholders and any value not starting with a number.
func parseCount(v string) *int64 {
	m := leadingUintRE.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

// parseHostGB reads a "Host Reads"/"Host Writes" value. Upstream prints an
// integer number of GB ("20272 GB"), so a missing unit is assumed to be GB.
// Other decimal units are converted to GB.
func parseHostGB(v string) *int64 {
	gb, ok := parseSizeGB(v, true)
	if !ok || math.IsNaN(gb) || math.IsInf(gb, 0) || gb < 0 {
		return nil
	}
	gb = math.Round(gb)
	if gb >= float64(math.MaxInt64) {
		return nil
	}
	n := int64(gb)
	return &n
}

// parseSizeGB reads the leading "<number> <unit>" size, converting decimal
// units to GB (1 GB = 1000 MB = 10^9 bytes, matching CrystalDiskInfo's
// labels). When assumeGB is true, a bare number without a unit is accepted as
// GB; otherwise a unit is required.
func parseSizeGB(v string, assumeGB bool) (float64, bool) {
	if m := sizeRE.FindStringSubmatch(v); m != nil {
		n, err := parseLocalizedFloat(m[1])
		if err != nil {
			return 0, false
		}
		switch strings.ToUpper(m[2]) {
		case "B":
			n /= 1e9
		case "KB":
			n /= 1e6
		case "MB":
			n /= 1e3
		case "GB":
		case "TB":
			n *= 1e3
		case "PB":
			n *= 1e6
		default:
			return 0, false
		}
		return n, true
	}
	if assumeGB {
		if m := leadingFloatRE.FindStringSubmatch(v); m != nil {
			if n, err := parseLocalizedFloat(m[1]); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}

// parseTemperatureC reads the Celsius value printed by CrystalDiskInfo
// ("37 C (98 F)"). A value with only Fahrenheit is converted to Celsius. A bare
// number is accepted as Celsius. "Unknown"/"Неизвестно" and other non-values
// yield nil.
func parseTemperatureC(v string) *int {
	if m := tempCelsiusRE.FindStringSubmatch(v); m != nil {
		if f, err := parseLocalizedFloat(m[1]); err == nil {
			if n, ok := roundedInt(f); ok {
				return intPtr(n)
			}
		}
	}
	if m := tempFahrRE.FindStringSubmatch(v); m != nil {
		if f, err := parseLocalizedFloat(m[1]); err == nil {
			if n, ok := roundedInt((f - 32) * 5 / 9); ok {
				return intPtr(n)
			}
		}
	}
	if m := leadingFloatRE.FindStringSubmatch(v); m != nil {
		if f, err := parseLocalizedFloat(m[1]); err == nil {
			if n, ok := roundedInt(f); ok {
				return intPtr(n)
			}
		}
	}
	return nil
}

// roundedInt rounds f to the nearest integer and rejects values that are not
// finite or do not fit in an int32. This keeps absurd numeric text (for
// example a 30-digit "temperature") from wrapping around when converted to
// int, while still reporting any physically plausible reading verbatim.
func roundedInt(f float64) (int, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	f = math.Round(f)
	if f < float64(math.MinInt32) || f > float64(math.MaxInt32) {
		return 0, false
	}
	return int(f), true
}

func parseLocalizedFloat(s string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
}

func intPtr(n int) *int { return &n }

// attributeRawToken reports whether tok looks like a S.M.A.R.T. raw-value
// hex token: an even number of hex digits, at least 6 (3 bytes). Upstream
// prints 6, 7, 8 or 9 bytes depending on the drive/vendor and table type.
func attributeRawToken(tok string) bool {
	if len(tok) < 6 || len(tok) > 64 || len(tok)%2 != 0 {
		return false
	}
	for i := 0; i < len(tok); i++ {
		c := tok[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// parseAttribute parses one row of the human-readable S.M.A.R.T. table.
//
// Upstream rows have one of these shapes:
//
//	NVMe:  ID RawHex Name
//	SATA:  ID Cur Wor Thr RawHex Name      (RawHex may be 6, 7 or 8 bytes)
//	vendor variants with fewer normalised values and 8- or 9-byte raw values
//
// The raw token is found as the first even-length hex token of at least six
// digits after the ID. Tokens between the ID and the raw token are treated as
// current, worst and threshold, in that order. A row needs an ID, a raw token
// and a non-empty name.
func parseAttribute(line string) (Attribute, bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return Attribute{}, false
	}
	id := fields[0]
	if !attributeIDRE.MatchString(id) {
		return Attribute{}, false
	}

	rawIdx := -1
	for i := 1; i < len(fields); i++ {
		if attributeRawToken(fields[i]) {
			rawIdx = i
			break
		}
	}
	if rawIdx < 0 || rawIdx >= len(fields)-1 {
		return Attribute{}, false
	}

	name := strings.Join(fields[rawIdx+1:], " ")
	if name == "" {
		return Attribute{}, false
	}

	attr := Attribute{
		ID:     strings.ToUpper(id),
		Name:   name,
		RawHex: strings.ToUpper(fields[rawIdx]),
	}
	if len(attr.ID) == 1 {
		attr.ID = "0" + attr.ID
	}
	if v, err := strconv.ParseUint(attr.RawHex, 16, 64); err == nil {
		attr.RawValue = &v
	}

	stats := fields[1:rawIdx]
	if len(stats) > 0 {
		attr.Current = parseAttributeStat(stats[0])
	}
	if len(stats) > 1 {
		attr.Worst = parseAttributeStat(stats[1])
	}
	if len(stats) > 2 {
		attr.Threshold = parseAttributeStat(stats[2])
	}
	return attr, true
}

// parseAttributeStat reads a normalised SATA value. CrystalDiskInfo pads small
// values with underscores ("__0", "_50") and prints "---" when a threshold is
// not available; both styles are handled.
func parseAttributeStat(tok string) *int {
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.Trim(tok, "-") == "" {
		return nil
	}
	tok = strings.TrimLeft(tok, "_")
	if tok == "" {
		return nil
	}
	n, err := strconv.Atoi(tok)
	if err != nil || n < 0 {
		return nil
	}
	return &n
}
