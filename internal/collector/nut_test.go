package collector

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestParseNutVarLine(t *testing.T) {
	cases := []struct {
		line  string
		name  string
		value string
	}{
		{`VAR ups battery.charge "100"`, "battery.charge", "100"},
		{`VAR ups ups.model "Smart \"UPS\" 1500"`, "ups.model", `Smart "UPS" 1500`},
		{`VAR ups ups.status "OL"`, "ups.status", "OL"},
	}
	for _, c := range cases {
		name, value, ok := parseNutVarLine(c.line)
		if !ok || name != c.name || value != c.value {
			t.Errorf("parseNutVarLine(%q) = %q,%q,%v want %q,%q", c.line, name, value, ok, c.name, c.value)
		}
	}
	if _, _, ok := parseNutVarLine("BEGIN LIST VAR ups"); ok {
		t.Fatal("非 VAR 行不应解析成功")
	}
}

func TestNutVarsToFields(t *testing.T) {
	vars := map[string]string{
		"ups.status":            "OB LB",
		"battery.runtime":       "600",
		"battery.runtime.low":   "120",
		"input.voltage":         "230.5",
		"output.voltage":        "229.8",
		"ups.load":              "22",
		"battery.charge":        "88",
		"battery.voltage":       "26.4",
		"ups.temperature":       "31.5",
		"device.model":          "Smart UPS 1500",
		"device.serial":         "AS123",
		"device.mfr":            "APC",
		"ups.firmware":          "2.1",
		"ups.test.result":       "Done and passed",
		"ups.beeper.status":     "enabled",
		"driver.name":           "usbhid-ups",
		"driver.parameter.port": "auto",
		"device.type":           "ups",
	}
	fields := nutVarsToFields(vars)
	want := map[string]string{
		"STATUS":            "LOWBATT",
		"TIMELEFT":          "10.0",
		"MINTIMEL":          "2.0",
		"LINEV":             "230.5",
		"OUTPUTV":           "229.8",
		"LOADPCT":           "22",
		"BCHARGE":           "88",
		"BATTV":             "26.4",
		"ITEMP":             "31.5",
		"MODEL":             "Smart UPS 1500",
		"SERIALNO":          "AS123",
		"MFG":               "APC",
		"FIRMWARE":          "2.1",
		"SELFTEST":          "Done and passed",
		"ups.beeper.status": "enabled",
	}
	for key, value := range want {
		if fields[key] != value {
			t.Errorf("fields[%q] = %q want %q", key, fields[key], value)
		}
	}
	for _, key := range []string{"driver.name", "driver.parameter.port", "device.type"} {
		if _, ok := fields[key]; ok {
			t.Errorf("驱动元数据 %q 不应保留", key)
		}
	}
}

func TestFetchNUT(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		line, _ := reader.ReadString('\n')
		if strings.TrimSpace(line) != "LIST VAR ups" {
			return
		}
		_, _ = conn.Write([]byte("NETVER 1.3\n" +
			"BEGIN LIST VAR ups\n" +
			"VAR ups ups.status \"OL CHRG\"\n" +
			"VAR ups battery.charge \"100\"\n" +
			"VAR ups battery.runtime \"1800\"\n" +
			"VAR ups input.voltage \"231.0\"\n" +
			"END LIST VAR ups\n"))
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	fields, err := FetchNUT(context.Background(), "127.0.0.1", port, "ups", 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if fields["STATUS"] != "ONLINE" {
		t.Fatalf("STATUS = %q", fields["STATUS"])
	}
	if fields["BCHARGE"] != "100" || fields["TIMELEFT"] != "30.0" || fields["LINEV"] != "231.0" {
		t.Fatalf("NUT 字段映射错误: %+v", fields)
	}
}

func TestFetchNUTUnknownUPS(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		_, _ = reader.ReadString('\n')
		_, _ = conn.Write([]byte("ERR UNKNOWN-UPS\n"))
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	_, err = FetchNUT(context.Background(), "127.0.0.1", port, "missing", 2*time.Second)
	if err == nil || !strings.Contains(err.Error(), "不存在该 UPS") {
		t.Fatalf("错误信息不符合预期: %v", err)
	}
}

func TestParseFieldsKeepsRawKeyCase(t *testing.T) {
	r := ParseFields(map[string]string{"ups.beeper.status": "enabled", "LINEV": "230.0 Volts"})
	if r.Raw["ups.beeper.status"] != "enabled" {
		t.Fatalf("原始键名大小写未保留: %+v", r.Raw)
	}
	if r.LineV == nil || *r.LineV != 230 {
		t.Fatalf("LINEV 解析错误: %v", r.LineV)
	}
}
