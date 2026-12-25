package thermal

import "math"

// Mock profiles model expected shapes of real thermal logs. They are only test
// inputs: the temperatures are synthetic and must never be shown as hardware
// measurements.

func ptr(v float64) *float64 { return &v }

// mockProfile builds 20 s idle, 300 s load and 60 s cooldown. The load curve
// approaches plateau with a 45 s time constant; a throttled profile drops its
// frequency and sets the explicit Throttled flag after 90 s under load.
func mockProfile(id, title, kind string, limit, idle, plateau float64, throttle bool, hotspotDelta float64) Profile {
	p := Profile{ID: id, Title: title, Kind: kind, LimitC: limit, AmbientC: ptr(22), Mock: true}
	baseFreq, throttledFreq := 3400.0, 2400.0
	if kind == "gpu" {
		baseFreq, throttledFreq = 1800.0, 1200.0
	}
	basePower, throttledPower := 65.0, 45.0
	if kind == "gpu" {
		basePower, throttledPower = 150.0, 90.0
	}
	add := func(second int, phase string, load, temp float64, th bool, hotDelta float64) {
		s := Sample{Second: second, Phase: phase, LoadPct: load, TempC: round1(temp)}
		if hotDelta > 0 {
			s.HotspotC = ptr(round1(temp + hotDelta))
		}
		freq, power := baseFreq, basePower
		if th {
			freq, power = throttledFreq, throttledPower
		}
		s.FreqMHz, s.PowerW = ptr(freq), ptr(power)
		s.Throttled = th
		p.Samples = append(p.Samples, s)
	}
	for i := 0; i < 20; i++ {
		add(i, "idle", 2, idle+0.3*math.Sin(float64(i)), false, 0)
	}
	for i := 0; i < 300; i++ {
		t := float64(i)
		frac := 1 - math.Exp(-t/45)
		temp := idle + (plateau-idle)*frac + 0.25*math.Sin(t/7)
		th := throttle && i >= 90
		add(20+i, "load", 100, temp, th, hotspotDelta)
	}
	for i := 0; i < 60; i++ {
		t := float64(i)
		temp := plateau - (plateau-idle)*0.8*(1-math.Exp(-t/25))
		add(320+i, "cooldown", 0, temp, false, 0)
	}
	return p
}

func goodCPUProfile() Profile {
	return mockProfile("cpu-good-paste", tr("CPU: хорошая паста / нормальное охлаждение", "CPU: good paste / normal cooling"), "cpu", 100, 39, 69, false, 0)
}

func driedPasteCPUProfile() Profile {
	return mockProfile("cpu-dried-paste", tr("CPU: сухая паста или плохой прижим", "CPU: dried paste or poor mounting"), "cpu", 100, 46, 97, true, 0)
}

func looseMountCPUProfile() Profile {
	return mockProfile("cpu-loose-mount", tr("CPU: радиатор плохо прилегает", "CPU: heatsink is poorly seated"), "cpu", 100, 44, 99, true, 0)
}

func dustyCoolerCPUProfile() Profile {
	return mockProfile("cpu-dust-fan", tr("CPU: пыль или слабый вентилятор", "CPU: dust or a weak fan"), "cpu", 100, 45, 86, false, 0)
}

func fanFailureCPUProfile() Profile {
	return mockProfile("cpu-fan-failure", tr("CPU: вентилятор не справляется", "CPU: the fan cannot keep up"), "cpu", 100, 51, 96, true, 0)
}

func goodGPUProfile() Profile {
	return mockProfile("gpu-good-paste", tr("GPU: хорошая паста / нормальное охлаждение", "GPU: good paste / normal cooling"), "gpu", 95, 38, 71, false, 12)
}

func dustyCoolerGPUProfile() Profile {
	return mockProfile("gpu-dust-fan", tr("GPU: пыль или слабый вентилятор", "GPU: dust or a weak fan"), "gpu", 95, 42, 86, false, 14)
}

func driedPasteGPUProfile() Profile {
	return mockProfile("gpu-dried-paste", tr("GPU: сухая паста или плохой прижим", "GPU: dried paste or poor mounting"), "gpu", 95, 48, 99, true, 16)
}

func noisySensorProfile() Profile {
	p := goodCPUProfile()
	p.ID, p.Title = "cpu-noisy-sensor", tr("CPU: шумный датчик температуры", "CPU: noisy temperature sensor")
	for i := range p.Samples {
		if p.Samples[i].Phase == "load" && i%2 == 0 {
			p.Samples[i].TempC = 125
			p.Samples[i].HotspotC = nil
		}
	}
	return p
}

func missingSensorProfile() Profile {
	p := goodCPUProfile()
	p.ID, p.Title = "cpu-no-sensor", tr("CPU: датчик температуры не отвечает", "CPU: temperature sensor is not responding")
	for i := range p.Samples {
		p.Samples[i].TempC = 0
	}
	return p
}

// NamedMocks returns the available mock scenarios by CLI-friendly name.
func NamedMocks() map[string]Profile {
	return map[string]Profile{
		"cpu-good":      goodCPUProfile(),
		"cpu-dried":     driedPasteCPUProfile(),
		"cpu-loose":     looseMountCPUProfile(),
		"cpu-dust":      dustyCoolerCPUProfile(),
		"cpu-fan":       fanFailureCPUProfile(),
		"gpu-good":      goodGPUProfile(),
		"gpu-dust":      dustyCoolerGPUProfile(),
		"gpu-dried":     driedPasteGPUProfile(),
		"cpu-noisy":     noisySensorProfile(),
		"cpu-no-sensor": missingSensorProfile(),
	}
}
