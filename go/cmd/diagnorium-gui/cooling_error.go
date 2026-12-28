//go:build windows

package main

import (
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

// coolingParseMessage turns the thermal parser errors into actionable,
// localized copy. The parser is shared with the CLI and returns short Russian
// diagnostics; the GUI must explain what kind of file is expected instead of
// showing a raw parser error to a user who picked the wrong CSV.
func coolingParseMessage(err error) string {
	if err == nil {
		return ""
	}
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "пустой csv"):
		return applang.T(
			"Файл пустой. Нужен CSV-лог датчиков HWiNFO, записанный во время проверки охлаждения.",
			"The file is empty. Choose an HWiNFO sensor CSV log recorded during the cooling check.")
	case strings.Contains(s, "слишком мало строк"):
		return applang.T(
			"В файле слишком мало строк для теплового профиля. Запишите хотя бы ~20–60 с покоя, нагрузку 1–2 минуты и ~30–60 с остывания.",
			"The file has too few rows for a thermal profile. Record at least ~20–60 s at idle, 1–2 minutes under load and ~30–60 s of cooldown.")
	case strings.Contains(s, "не найдена колонка температуры"):
		return applang.T(
			"В CSV не найден столбец температуры. Нужен CSV-лог датчиков HWiNFO (например, «CPU Package [°C]»), а не отчёт AIDA64 или другой файл.",
			"No temperature column was found in the CSV. Choose an HWiNFO sensor CSV log (for example, “CPU Package [°C]”), not an AIDA64 report or another file.")
	case strings.Contains(s, "не найдена колонка загрузки"):
		return applang.T(
			"В CSV не найден столбец загрузки. Включите в HWiNFO запись датчиков загрузки (CPU Total Usage [%]) и выберите этот CSV-лог.",
			"No load column was found in the CSV. Enable load sensors in HWiNFO (CPU Total Usage [%]) and choose that CSV log.")
	case strings.Contains(s, "нет строк с числовой температурой"):
		return applang.T(
			"В CSV не найдено строк с температурой и загрузкой. Убедитесь, что это CSV-лог датчиков HWiNFO, а не отчёт другой программы.",
			"No rows with temperature and load were found in the CSV. Make sure it is an HWiNFO sensor CSV log, not a report from another program.")
	case strings.Contains(s, "не удалось разобрать csv"):
		return applang.T(
			"Не удалось разобрать файл как CSV. Проверьте, что это CSV-лог датчиков HWiNFO, и попробуйте ещё раз.",
			"The file could not be parsed as CSV. Make sure it is an HWiNFO sensor CSV log and try again.")
	default:
		return applang.T(
			"Не удалось разобрать CSV. Убедитесь, что это CSV-лог датчиков HWiNFO, а не отчёт другой программы.",
			"Could not parse the CSV. Make sure it is an HWiNFO sensor CSV log, not a report from another program.")
	}
}
