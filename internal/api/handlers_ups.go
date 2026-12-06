package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/xushier/upscout/internal/collector"
	"github.com/xushier/upscout/internal/store"
)

type childView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Status    string `json:"status"`
	LinkState string `json:"link_state"`
}

type upsView struct {
	ID                int64             `json:"id"`
	Name              string            `json:"name"`
	Host              string            `json:"host"`
	Port              int               `json:"port"`
	Protocol          string            `json:"protocol"`
	NutName           string            `json:"nut_name"`
	Role              string            `json:"role"`
	MasterHost        string            `json:"master_host"`
	Enabled           bool              `json:"enabled"`
	Status            string            `json:"status"`
	Online            bool              `json:"online"`
	Hostname          string            `json:"hostname"`
	Model             string            `json:"model"`
	SerialNo          string            `json:"serialno"`
	Firmware          string            `json:"firmware"`
	LineV             *float64          `json:"linev"`
	LoadPct           *float64          `json:"loadpct"`
	BCharge           *float64          `json:"bcharge"`
	TimeLeft          *float64          `json:"timeleft"`
	BattV             *float64          `json:"battv"`
	ITemp             *float64          `json:"itemp"`
	BatteryDate       string            `json:"battery_date"`
	BatteryDateManual string            `json:"battery_date_manual"`
	BatteryAgeMonths  int               `json:"battery_age_months"`
	Raw               map[string]string `json:"raw"`
	CommFailures      int               `json:"comm_failures"`
	LastError         string            `json:"last_error,omitempty"`
	UpdatedAt         int64             `json:"updated_at"`
	ParentID          *int64            `json:"parent_id"`
	LinkState         *string           `json:"link_state"`
	LinkHint          string            `json:"link_hint,omitempty"`
	MutedUntil        int64             `json:"muted_until"`
	MuteReason        string            `json:"mute_reason"`
	Children          []childView       `json:"children"`
}

func (s *Server) buildUpsViews() ([]upsView, error) {
	list, err := s.store.ListUps()
	if err != nil {
		return nil, err
	}
	snaps := s.manager.Snapshots()
	views := make([]upsView, 0, len(list))
	byID := make(map[int64]upsView, len(list))
	for _, u := range list {
		sn := snaps[u.ID]
		if sn.Status == "" {
			sn.Status = "UNKNOWN"
		}
		batteryDate := strings.TrimSpace(u.BatteryDate)
		if batteryDate == "" {
			batteryDate = strings.TrimSpace(sn.BatteryDate)
		}
		ageMonths := -1
		if months, ok := collector.BatteryAgeMonths(batteryDate, time.Now()); ok {
			ageMonths = months
		}
		v := upsView{
			ID: u.ID, Name: u.Name, Host: u.Host, Port: u.Port, Protocol: u.Protocol, NutName: u.NutName, Role: u.Role,
			MasterHost: u.MasterHost, Enabled: u.Enabled,
			Status: sn.Status, Online: sn.Online,
			Hostname: sn.Hostname, Model: sn.Model, SerialNo: sn.SerialNo, Firmware: sn.Firmware,
			LineV: sn.LineV, LoadPct: sn.LoadPct, BCharge: sn.BCharge, TimeLeft: sn.TimeLeft,
			BattV: sn.BattV, ITemp: sn.ITemp, BatteryDate: batteryDate, BatteryDateManual: u.BatteryDate, BatteryAgeMonths: ageMonths,
			Raw:          sn.Raw,
			CommFailures: sn.CommFailures, LastError: sn.LastError, UpdatedAt: sn.LastSuccess,
			MutedUntil: u.MutedUntil, MuteReason: u.MuteReason,
			Children: []childView{},
		}
		if u.ParentID.Valid {
			pid := u.ParentID.Int64
			v.ParentID = &pid
		}
		if u.LinkState.Valid {
			ls := u.LinkState.String
			v.LinkState = &ls
		}
		views = append(views, v)
		byID[u.ID] = v
	}
	for i := range views {
		v := &views[i]
		for _, child := range views {
			if child.ParentID != nil && *child.ParentID == v.ID {
				ls := ""
				if child.LinkState != nil {
					ls = *child.LinkState
				}
				v.Children = append(v.Children, childView{ID: child.ID, Name: child.Name, Host: child.Host, Status: child.Status, LinkState: ls})
			}
		}
	}
	applyLinkHints(views)
	return views, nil
}

func applyLinkHints(views []upsView) {
	groups := map[string][]int{}
	for i, v := range views {
		if v.SerialNo == "" {
			continue
		}
		groups[v.SerialNo] = append(groups[v.SerialNo], i)
	}
	for _, idxs := range groups {
		if len(idxs) < 2 {
			continue
		}
		hostnames := map[string]struct{}{}
		for _, i := range idxs {
			if h := strings.TrimSpace(views[i].Hostname); h != "" {
				hostnames[h] = struct{}{}
			}
		}
		if len(hostnames) < 2 {
			continue
		}
		for _, i := range idxs {
			if views[i].ParentID == nil {
				views[i].LinkHint = "疑似主从关系，请确认"
			}
		}
	}
}

func (s *Server) handleListUps(w http.ResponseWriter, _ *http.Request) {
	views, err := s.buildUpsViews()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "读取 UPS 列表失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": views})
}

type upsRequest struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Protocol    string `json:"protocol"`
	NutName     string `json:"nut_name"`
	BatteryDate string `json:"battery_date"`
	Role        string `json:"role"`
	MasterHost  string `json:"master_host"`
	Enabled     *bool  `json:"enabled"`
}

func normalizeUpsRequest(req *upsRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Host = strings.TrimSpace(req.Host)
	req.MasterHost = strings.TrimSpace(req.MasterHost)
	req.BatteryDate = strings.TrimSpace(req.BatteryDate)
	req.Protocol = strings.ToLower(strings.TrimSpace(req.Protocol))
	req.NutName = strings.TrimSpace(req.NutName)
	if req.BatteryDate != "" {
		t, err := time.ParseInLocation("2006-01-02", req.BatteryDate, time.Local)
		if err != nil {
			return fmt.Errorf("电池安装日期格式应为 YYYY-MM-DD")
		}
		req.BatteryDate = t.Format("2006-01-02")
	}
	if req.Name == "" {
		return fmt.Errorf("名称不能为空")
	}
	if req.Host == "" || strings.ContainsAny(req.Host, " /\\") {
		return fmt.Errorf("host 只填 IP 或域名")
	}
	if req.Protocol == "" {
		req.Protocol = store.ProtocolApcupsd
	}
	if req.Protocol != store.ProtocolApcupsd && req.Protocol != store.ProtocolNUT {
		return fmt.Errorf("服务类型仅支持 apcupsd 或 nut")
	}
	if req.Protocol == store.ProtocolNUT {
		if req.NutName == "" {
			req.NutName = "ups"
		}
		if strings.ContainsAny(req.NutName, " \t\"'") {
			return fmt.Errorf("NUT UPS 名称不能包含空格或引号")
		}
	} else {
		req.NutName = "ups"
	}
	if req.Port == 0 {
		if req.Protocol == store.ProtocolNUT {
			req.Port = 3493
		} else {
			req.Port = 3551
		}
	}
	if req.Port < 1 || req.Port > 65535 {
		return fmt.Errorf("端口需在 1-65535 之间")
	}
	if req.Role == "" {
		req.Role = "master"
	}
	if req.Role != "master" && req.Role != "slave" {
		return fmt.Errorf("role 必须是 master 或 slave")
	}
	if req.Role == "master" {
		req.MasterHost = ""
	}
	if req.Role == "slave" && req.MasterHost == "" {
		return fmt.Errorf("从节点需要填写 master_host")
	}
	return nil
}

func (s *Server) handleCreateUps(w http.ResponseWriter, r *http.Request) {
	var req upsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	if err := normalizeUpsRequest(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	u := &store.UPS{Name: req.Name, Host: req.Host, Port: req.Port, Protocol: req.Protocol, NutName: req.NutName, BatteryDate: req.BatteryDate, Role: req.Role, MasterHost: req.MasterHost, Enabled: enabled}
	if err := s.store.CreateUps(u); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "保存 UPS 失败")
		return
	}
	s.manager.Reload()
	views, _ := s.buildUpsViews()
	for _, v := range views {
		if v.ID == u.ID {
			writeJSON(w, http.StatusCreated, v)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": u.ID})
}

func (s *Server) handleUpdateUps(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	old, err := s.store.GetUps(id)
	if err != nil {
		if !mapStoreError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal", "读取 UPS 失败")
		}
		return
	}
	var req upsRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	if err := normalizeUpsRequest(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}
	u := *old
	u.Name, u.Host, u.Port, u.Role, u.MasterHost = req.Name, req.Host, req.Port, req.Role, req.MasterHost
	u.Protocol, u.NutName, u.BatteryDate = req.Protocol, req.NutName, req.BatteryDate
	if req.Enabled != nil {
		u.Enabled = *req.Enabled
	}
	if err := s.store.UpdateUps(&u); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "保存 UPS 失败")
		return
	}
	hostChanged := old.Host != u.Host || old.Port != u.Port || old.Protocol != u.Protocol || old.NutName != u.NutName
	masterChanged := old.MasterHost != u.MasterHost || old.Role != u.Role
	if hostChanged {
		_ = s.store.SetLastSerial(u.ID, "")
	}
	if hostChanged || masterChanged {
		_ = s.store.SetLink(u.ID, nil, "")
	}
	s.manager.Reload()
	views, _ := s.buildUpsViews()
	for _, v := range views {
		if v.ID == u.ID {
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteUps(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	if err := s.store.DeleteUps(id); err != nil {
		if mapStoreError(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "删除 UPS 失败")
		return
	}
	s.manager.Reload()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type linkRequest struct {
	Action string `json:"action"`
}

func (s *Server) handleLinkUps(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	var req linkRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	u, err := s.store.GetUps(id)
	if err != nil {
		if !mapStoreError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal", "读取 UPS 失败")
		}
		return
	}
	switch req.Action {
	case "confirm":
		if !u.ParentID.Valid {
			writeError(w, http.StatusBadRequest, "no_parent", "当前没有可确认的关联")
			return
		}
		if err := s.store.SetLink(id, &u.ParentID.Int64, "confirmed"); err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "更新关联失败")
			return
		}
	case "unlink":
		if err := s.store.SetLink(id, nil, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "更新关联失败")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "invalid_action", "action 必须是 confirm 或 unlink")
		return
	}
	s.manager.Reload()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type muteRequest struct {
	Minutes int    `json:"minutes"`
	Reason  string `json:"reason"`
}

const maxMuteMinutes = 30 * 24 * 60

func (s *Server) handleMuteUps(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	var req muteRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求体格式错误")
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Minutes < 0 || req.Minutes > maxMuteMinutes {
		writeError(w, http.StatusBadRequest, "invalid_duration", "静默时长需在 0-43200 分钟之间")
		return
	}
	if len([]rune(req.Reason)) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_reason", "静默原因不能超过 120 个字符")
		return
	}
	var until int64
	if req.Minutes > 0 {
		until = time.Now().Add(time.Duration(req.Minutes) * time.Minute).Unix()
	}
	s.applyUpsMute(w, id, until, req.Reason)
}

func (s *Server) handleUnmuteUps(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	s.applyUpsMute(w, id, 0, "")
}

func (s *Server) applyUpsMute(w http.ResponseWriter, id, until int64, reason string) {
	if err := s.store.SetUpsMute(id, until, reason); err != nil {
		if !mapStoreError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal", "保存静默设置失败")
		}
		return
	}
	s.manager.ApplyMute(id, until, reason)
	views, _ := s.buildUpsViews()
	for _, v := range views {
		if v.ID == id {
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSamples(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "无效的 ID")
		return
	}
	if _, err := s.store.GetUps(id); err != nil {
		if !mapStoreError(w, err) {
			writeError(w, http.StatusInternalServerError, "internal", "读取 UPS 失败")
		}
		return
	}
	items, resolved, err := s.querySamples(id, r.URL.Query())
	if err != nil {
		var qe *sampleQueryError
		if errors.As(err, &qe) {
			writeError(w, qe.status, qe.code, qe.message)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal", "查询历史数据失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"step": resolved, "items": items})
}

type sampleQueryError struct {
	status  int
	code    string
	message string
}

func (e *sampleQueryError) Error() string { return e.message }

// querySamples 解析时间范围与采样精度并读取历史数据，供 JSON 查询与 CSV 导出复用。
func (s *Server) querySamples(id int64, q url.Values) ([]store.Sample, string, error) {
	now := time.Now().Unix()
	to := parseIntDefault(q.Get("to"), now)
	from := parseIntDefault(q.Get("from"), to-3600)
	if from >= to {
		return nil, "", &sampleQueryError{http.StatusBadRequest, "invalid_range", "from 必须小于 to"}
	}
	if to-from > 366*86400 {
		return nil, "", &sampleQueryError{http.StatusBadRequest, "invalid_range", "时间区间不能超过 366 天"}
	}
	stepReq := q.Get("step")
	if stepReq == "" {
		stepReq = "auto"
	}
	var items []store.Sample
	var err error
	resolved := stepReq
	switch stepReq {
	case "raw":
		if to-from > 7*86400 {
			return nil, "", &sampleQueryError{http.StatusBadRequest, "invalid_range", "raw 数据最长支持 7 天"}
		}
		items, err = s.store.QueryRaw(id, from, to)
	case "5m":
		items, err = s.store.QueryAgg(id, from, to, 300)
	case "auto":
		span := to - from
		switch {
		case span <= 2*3600:
			resolved = "raw"
			items, err = s.store.QueryRaw(id, from, to)
		case span <= 8*86400:
			resolved = "5m"
			items, err = s.store.QueryAgg(id, from, to, 300)
		case span <= 35*86400:
			resolved = "30m"
			items, err = s.store.QueryAgg(id, from, to, 1800)
		default:
			resolved = "6h"
			items, err = s.store.QueryAgg(id, from, to, 21600)
		}
	default:
		return nil, "", &sampleQueryError{http.StatusBadRequest, "invalid_step", "step 仅支持 raw / 5m / auto"}
	}
	if err != nil {
		return nil, "", err
	}
	if items == nil {
		items = []store.Sample{}
	}
	return items, resolved, nil
}

func parseID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}

func parseIntDefault(v string, def int64) int64 {
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return def
	}
	return n
}
