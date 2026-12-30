package concisehtml

import (
	"math"
	"strconv"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

// BatteryTile is the presentation model for the in-app "Батарея" tile. It is
// filled when a real battery was found, and also (with DataUnavailable) when
// Windows did not say whether a battery exists. nil fields mean "no data" and
// are never rendered as zero. The JSON schema 0.2 report keeps the raw battery
// section; this tile only mirrors it for the result screen.
type BatteryTile struct {
	DataUnavailable bool     `json:"data_unavailable,omitempty"`
	DesignWh        *float64 `json:"design_wh,omitempty"`
	FullWh          *float64 `json:"full_wh,omitempty"`
	RemainingWh     *float64 `json:"remaining_wh,omitempty"`
	RetentionPct    *float64 `json:"retention_pct,omitempty"`
	WearPct         *float64 `json:"wear_pct,omitempty"`
	ChargePct       *float64 `json:"charge_pct,omitempty"`
	Cycles          *int     `json:"cycles,omitempty"`
	PowerOnline     *bool    `json:"power_online,omitempty"`
	Charging        *bool    `json:"charging,omitempty"`
	Discharging     *bool    `json:"discharging,omitempty"`
	RuntimeNowMin   *int     `json:"runtime_now_min,omitempty"`
	RuntimeFullMin  *int     `json:"runtime_full_min,omitempty"`
	RuntimeNewMin   *int     `json:"runtime_new_min,omitempty"`
	RuntimeSource   string   `json:"runtime_source,omitempty"`
	Count           int      `json:"count,omitempty"`
}

// BatteryTileFor returns nil when Windows explicitly reported no battery
// (desktop, VM) so the UI can simply hide the tile. Absence is not an error.
// When the absence of a battery could not be confirmed, it returns a tile with
// DataUnavailable so the UI says "could not get battery information" instead
// of silently pretending there is no battery.
func BatteryTileFor(r *reportmodel.Report) *BatteryTile {
	if r == nil || r.Battery == nil {
		return nil
	}
	b := r.Battery
	if !b.Present {
		if b.DataUnavailable {
			return &BatteryTile{DataUnavailable: true}
		}
		return nil
	}
	return &BatteryTile{
		DesignWh:       b.DesignWh,
		FullWh:         b.FullWh,
		RemainingWh:    b.RemainingWh,
		RetentionPct:   b.RetentionPct,
		WearPct:        b.WearPct,
		ChargePct:      b.ChargePct,
		Cycles:         b.CycleCount,
		PowerOnline:    b.PowerOnline,
		Charging:       b.Charging,
		Discharging:    b.Discharging,
		RuntimeNowMin:  b.RuntimeNowMin,
		RuntimeFullMin: b.RuntimeFullMin,
		RuntimeNewMin:  b.RuntimeNewMin,
		RuntimeSource:  b.RuntimeSource,
		Count:          b.Count,
	}
}

// batteryBlock is the preformatted HTML section for the concise report.
type batteryBlock struct {
	Unavailable bool
	Retention   string
	ShowBar     bool
	BarPct      int
	Meaning     string
	Rows        []kv
	Notes       []string
}

// fmt1 trim: one decimal, trailing ",0"/".0" removed, decimal separator by
// interface language.
func fmt1(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if applang.IsEN() {
		return strings.TrimSuffix(s, ".0")
	}
	s = strings.ReplaceAll(s, ".", ",")
	return strings.TrimSuffix(s, ",0")
}

func fmtWh(v *float64) string {
	if v == nil {
		return ""
	}
	if applang.IsEN() {
		return fmt1(*v) + " Wh"
	}
	return fmt1(*v) + " Вт·ч"
}

func fmtPct(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt1(*v) + "%"
}

func fmtMinutes(min int) string {
	if min <= 0 {
		return ""
	}
	h, m := min/60, min%60
	if applang.IsEN() {
		switch {
		case h > 0 && m > 0:
			return strconv.Itoa(h) + " h " + strconv.Itoa(m) + " min"
		case h > 0:
			return strconv.Itoa(h) + " h"
		default:
			return strconv.Itoa(m) + " min"
		}
	}
	switch {
	case h > 0 && m > 0:
		return strconv.Itoa(h) + " ч " + strconv.Itoa(m) + " мин"
	case h > 0:
		return strconv.Itoa(h) + " ч"
	default:
		return strconv.Itoa(m) + " мин"
	}
}

func batteryPowerText(r *reportmodel.Report) string {
	b := r.Battery
	if b == nil {
		return ""
	}
	online, charging, discharging := b.PowerOnline, b.Charging, b.Discharging
	if online != nil && *online {
		if charging != nil && *charging {
			return tr("от сети, заряжается", "plugged in, charging")
		}
		return tr("от сети", "plugged in")
	}
	if discharging != nil && *discharging {
		return tr("от батареи", "on battery")
	}
	if online != nil && !*online {
		return tr("от батареи", "on battery")
	}
	return ""
}

func batteryRuntimeNote(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "windows":
		return tr("оценка Windows", "Windows estimate")
	case "calculated":
		return tr("расчёт по текущему разряду", "calculated from the current discharge rate")
	default:
		return ""
	}
}

// batteryBlockFor formats the battery section; nil means "no battery found".
// A confirmed no-battery result renders nothing; an unavailable battery
// (Windows did not say whether one exists) renders an honest notice instead
// of an empty metric block.
func batteryBlockFor(r *reportmodel.Report) *batteryBlock {
	if r == nil || r.Battery == nil {
		return nil
	}
	b := r.Battery
	if !b.Present {
		if b.DataUnavailable {
			return &batteryBlock{
				Unavailable: true,
				Meaning: tr("Не удалось получить сведения о батарее: Windows не сообщила, есть ли она, и не отдала её параметры. Это не значит, что батареи нет. Проверьте службу WMI и повторите проверку.",
					"Could not get battery information: Windows did not say whether a battery is present and did not return its parameters. This does not mean there is no battery. Check the WMI service and run the check again."),
			}
		}
		return nil
	}
	out := &batteryBlock{}
	if b.RetentionPct != nil {
		out.Retention = fmtPct(b.RetentionPct)
		out.ShowBar = true
		pct := math.Max(0, math.Min(100, *b.RetentionPct))
		out.BarPct = int(math.Round(pct))
	}
	if b.RetentionPct != nil {
		ret := *b.RetentionPct
		wear := math.Max(0, 100-ret)
		if b.WearPct != nil {
			wear = math.Max(0, *b.WearPct)
		}
		if ret >= 95 {
			out.Meaning = tr("Ёмкость близка к проектной.", "Capacity is close to the design value.")
		} else {
			out.Meaning = trf("Батарея сохраняет примерно %s%% проектной ёмкости. При одинаковой нагрузке время работы может быть примерно на %s%% меньше.", "The battery retains about %s%% of its design capacity. At the same load, runtime may be about %s%% shorter.", fmt1(ret), fmt1(wear))
		}
	} else {
		out.Meaning = tr("Износ по доступным данным рассчитать нельзя: Windows не сообщила проектную или полную ёмкость.", "Wear cannot be calculated from the available data: Windows did not report the design or full-charge capacity.")
	}

	addRow := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			out.Rows = append(out.Rows, kv{label, value})
		}
	}
	addRow(tr("Проектная ёмкость", "Design capacity"), fmtWh(b.DesignWh))
	addRow(tr("Ёмкость при полном заряде", "Full charge capacity"), fmtWh(b.FullWh))
	addRow(tr("Остаточный заряд", "Remaining charge"), fmtWh(b.RemainingWh))
	addRow(tr("Текущий заряд", "Current charge"), fmtPct(b.ChargePct))
	if b.CycleCount != nil {
		addRow(tr("Циклы зарядки", "Charge cycles"), strconv.Itoa(*b.CycleCount))
	}
	addRow(tr("Питание", "Power"), batteryPowerText(r))
	nowNote := batteryRuntimeNote(b.RuntimeSource)
	if b.RuntimeNowMin != nil {
		v := "≈ " + fmtMinutes(*b.RuntimeNowMin)
		if nowNote != "" {
			v += " (" + nowNote + ")"
		}
		addRow(tr("Осталось при текущей нагрузке", "Remaining at the current load"), v)
	}
	if b.RuntimeFullMin != nil {
		addRow(tr("При полном заряде и той же нагрузке", "At full charge and the same load"), "≈ "+fmtMinutes(*b.RuntimeFullMin))
	}
	if b.RuntimeNewMin != nil {
		addRow(tr("Расчёт для новой батареи при той же нагрузке", "New battery at the same load (calculated)"), "≈ "+fmtMinutes(*b.RuntimeNewMin))
	}

	if b.Count > 1 {
		out.Notes = append(out.Notes, trf("Найдено батарей: %d. Показаны суммарные данные.", "Batteries found: %d. Combined data shown.", b.Count))
	}
	if b.DesignWh == nil || b.FullWh == nil {
		out.Notes = append(out.Notes, tr("Windows не сообщила часть данных о ёмкости — показаны только доступные значения.", "Windows did not report some capacity data; only the available values are shown."))
	}
	if b.DesignWh != nil && b.FullWh != nil {
		out.Notes = append(out.Notes, tr("Остаточная ёмкость = ёмкость при полном заряде / проектная ёмкость × 100%. Снижение = 100% − остаточная ёмкость. Это измеряемое соотношение, а не оценка состояния батареи.", "Retained capacity = full charge capacity / design capacity × 100%. Reduction = 100% − retained capacity. This is a measured ratio, not a battery health score."))
	}
	if b.RuntimeNowMin == nil && b.RuntimeFullMin == nil && b.RuntimeNewMin == nil {
		if b.PowerOnline != nil && *b.PowerOnline {
			out.Notes = append(out.Notes, tr("Питание от сети: оценка времени работы появляется на батарее.", "Plugged in: a runtime estimate appears on battery power."))
		} else {
			out.Notes = append(out.Notes, tr("Windows не дала оценку времени работы; для расчёта не хватило данных о разряде или ёмкости.", "Windows did not provide a runtime estimate; discharge or capacity data was insufficient for a calculation."))
		}
	}
	if b.RuntimeNowMin != nil || b.RuntimeFullMin != nil || b.RuntimeNewMin != nil {
		note := tr("Оценка времени — ориентир, а не замер: она зависит от нагрузки, яркости экрана и настроек питания.", "Runtime is an estimate, not a measurement: it depends on load, screen brightness and power settings.")
		if b.RuntimeNewMin != nil {
			note += tr(" Расчёт для новой батареи при той же нагрузке — не заявленная производителем автономность.", " The new-battery figure is a calculation at the current load, not the manufacturer's claimed battery life.")
		}
		out.Notes = append(out.Notes, note)
	}
	out.Notes = append(out.Notes, tr("Источник: данные Windows (WMI и системный статус питания).", "Source: Windows data (WMI and system power status)."))
	return out
}

// batteryTechnical builds the specialist appendix value.
func batteryTechnical(r *reportmodel.Report) string {
	block := batteryBlockFor(r)
	if block == nil {
		return ""
	}
	parts := make([]string, 0, len(block.Rows))
	for _, row := range block.Rows {
		parts = append(parts, row.Label+": "+row.Value)
	}
	return strings.Join(parts, "; ")
}

// BatteryLine is a compact single-line battery summary for the native fallback
// UI. It returns "" when Windows confirmed there is no battery, so callers can
// omit the line; if battery information could not be obtained, it says so.
func BatteryLine(r *reportmodel.Report) string {
	if r == nil || r.Battery == nil {
		return ""
	}
	b := r.Battery
	if !b.Present {
		if b.DataUnavailable {
			return tr("Батарея: не удалось получить сведения о батарее", "Battery: could not get battery information")
		}
		return ""
	}
	parts := []string{}
	switch {
	case b.RetentionPct != nil:
		line := trf("Батарея: %s%% проектной ёмкости", "Battery: %s%% of design capacity", fmt1(*b.RetentionPct))
		if b.FullWh != nil && b.DesignWh != nil {
			if applang.IsEN() {
				line += " (" + fmtWh(b.FullWh) + " of " + fmtWh(b.DesignWh) + ")"
			} else {
				line += " (" + fmtWh(b.FullWh) + " из " + fmtWh(b.DesignWh) + ")"
			}
		}
		parts = append(parts, line)
	case b.ChargePct != nil:
		parts = append(parts, trf("Батарея: заряд %s%%", "Battery: %s%% charged", fmt1(*b.ChargePct)))
	default:
		parts = append(parts, tr("Батарея найдена, но Windows не сообщила её параметры", "Battery found, but Windows did not report its parameters"))
	}
	if b.CycleCount != nil {
		parts = append(parts, trf("циклов: %d", "cycles: %d", *b.CycleCount))
	}
	runtime := ""
	switch {
	case b.RuntimeNowMin != nil:
		runtime = tr("сейчас ≈ ", "now ≈ ") + fmtMinutes(*b.RuntimeNowMin)
	case b.RuntimeFullMin != nil:
		runtime = tr("при полном заряде ≈ ", "at full charge ≈ ") + fmtMinutes(*b.RuntimeFullMin)
	case b.RuntimeNewMin != nil:
		runtime = tr("новая батарея ≈ ", "new battery ≈ ") + fmtMinutes(*b.RuntimeNewMin) + tr(" (не заявленная производителем автономность)", " (not the manufacturer's claimed battery life)")
	}
	if runtime != "" {
		parts = append(parts, runtime)
	}
	line := strings.Join(parts, " · ")
	if runtime != "" {
		line += tr(" · оценка, не замер", " · estimate, not a measurement")
	}
	return line
}
