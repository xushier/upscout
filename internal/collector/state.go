package collector

// Transition 描述一次状态迁移产生的事件。
type Transition struct {
	Type  string
	Level string
}

// StateTransitions 返回状态迁移对应的事件（不含通信中断/恢复与序列号变更）。
func StateTransitions(prev, next string) []Transition {
	if prev == "" || prev == "UNKNOWN" || prev == next {
		return nil
	}
	switch next {
	case "LOWBATT":
		switch prev {
		case "ONLINE":
			return []Transition{{"ups.power.out", "critical"}, {"ups.lowbattery", "critical"}}
		case "ONBATT":
			return []Transition{{"ups.lowbattery", "critical"}}
		}
	case "ONBATT":
		switch prev {
		case "ONLINE":
			return []Transition{{"ups.power.out", "critical"}}
		case "LOWBATT":
			return []Transition{{"ups.battery.recovered", "info"}}
		}
	case "ONLINE":
		if prev == "ONBATT" || prev == "LOWBATT" {
			return []Transition{{"ups.power.back", "info"}}
		}
	}
	return nil
}
