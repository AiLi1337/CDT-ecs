package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
)

type OrphanAuditItem struct {
	Kind              string  `json:"kind"` // "idle_eip" | "unattached_disk" | "old_snapshot" | "keep_charging_stopped"
	ResourceID        string  `json:"resourceId"`
	Name              string  `json:"name"`
	GroupKey          string  `json:"groupKey"`
	GroupRemark       string  `json:"groupRemark"`
	RegionID          string  `json:"regionId"`
	SiteType          string  `json:"siteType"`
	Currency          string  `json:"currency"`
	Detail            string  `json:"detail"`
	CreatedAt         string  `json:"createdAt,omitempty"`
	EstMonthlyWaste   float64 `json:"estMonthlyWaste"`
	CanCleanup        bool    `json:"canCleanup"`
	CleanupLabel      string  `json:"cleanupLabel"`
	CleanupBlockedMsg string  `json:"cleanupBlockedMsg,omitempty"`
	AccountID         int64   `json:"accountId,omitempty"`
}

// scanOrphanResources audits all configured account groups for hidden cloud billing leaks (F1):
// 1. Unattached Available EIPs (hourly retention fee)
// 2. Unattached Available Cloud Disks
// 3. Snapshots not backing custom images (older than 7 days or any orphan snapshot)
// 4. Stopped ECS instances running in KeepCharging mode (still billed for CPU/RAM)
func (s *Server) scanOrphanResources(w http.ResponseWriter, r *http.Request) {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取账号组失败")
		return
	}
	accounts, _ := s.Store.LoadAccounts(false)
	items := make([]OrphanAuditItem, 0)
	warnings := make([]string, 0)
	now := time.Now()

	// Track EIPs intentionally retained in an active EIP replacement wizard so we warn rather than blindly delete.
	keptEIPs := map[string]bool{}
	if tasks, err := s.Store.ListActiveOrKeptEIPReplacements(); err == nil {
		for _, t := range tasks {
			if t.OldAllocationID != "" {
				keptEIPs[t.OldAllocationID] = true
			}
			if t.NewAllocationID != "" {
				keptEIPs[t.NewAllocationID] = true
			}
		}
	}

	// 1. Local check: Stopped instances billed under KeepCharging.
	groupByKey := map[string]app.AccountGroup{}
	for _, g := range groups {
		groupByKey[g.GroupKey] = g
	}
	for _, a := range accounts {
		if a.InstanceID == "" || a.CloudPresence == "missing" {
			continue
		}
		if a.InstanceStatus == "Stopped" && strings.EqualFold(a.StoppedMode, "KeepCharging") {
			g := groupByKey[a.GroupKey]
			normSite := app.NormalizeSiteType(a.SiteType)
			curr := "USD"
			est := 3.5
			if normSite == "china" {
				curr = "CNY"
				est = 25.0
			}
			isSpot := strings.HasPrefix(a.SpotStrategy, "Spot")
			blocked := ""
			if isSpot {
				blocked = "抢占式实例不支持阿里云 StopCharging 省钱停机"
			}
			items = append(items, OrphanAuditItem{
				Kind:              "keep_charging_stopped",
				ResourceID:        a.InstanceID,
				Name:              fallback(a.InstanceName, a.InstanceID),
				GroupKey:          a.GroupKey,
				GroupRemark:       fallback(g.Remark, fallback(a.Remark, a.AccessKeyID)),
				RegionID:          a.RegionID,
				SiteType:          normSite,
				Currency:          curr,
				Detail:            fmt.Sprintf("已停机但处于 KeepCharging 模式（仍在扣计算费） · 规格 %s", fallback(a.InstanceType, "未知")),
				EstMonthlyWaste:   est,
				CanCleanup:        !isSpot,
				CleanupLabel:      "标记省钱停机偏好",
				CleanupBlockedMsg: blocked,
				AccountID:         a.ID,
			})
		}
	}

	// 2. Cloud scan: deduplicated by (AccessKeyID + RegionID).
	scannedAKRegion := map[string]bool{}
	for _, g := range groups {
		if r.Context().Err() != nil {
			break
		}
		if g.AccessKeyID == "" || g.AccessKeySecret == "" || g.RegionID == "" {
			continue
		}
		key := g.AccessKeyID + "|" + g.RegionID
		if scannedAKRegion[key] {
			continue
		}
		scannedAKRegion[key] = true
		normSite := app.NormalizeSiteType(g.SiteType)
		curr := "USD"
		if normSite == "china" {
			curr = "CNY"
		}
		client := s.Cloud
		if s.CloudFactory != nil {
			client = s.CloudFactory(app.Account{
				AccessKeyID:     g.AccessKeyID,
				AccessKeySecret: g.AccessKeySecret,
				RegionID:        g.RegionID,
				SiteType:        g.SiteType,
			})
		}
		orphanClient, ok := client.(cloud.OrphanResourceClient)
		if !ok || client == nil {
			continue
		}
		gRemark := fallback(g.Remark, g.AccessKeyID)

		// Idle EIPs
		eipCtx, cancelEIP := context.WithTimeout(r.Context(), 8*time.Second)
		eips, eErr := orphanClient.DescribeAvailableEIPs(eipCtx, g.RegionID)
		cancelEIP()
		if eErr != nil {
			warnings = append(warnings, fmt.Sprintf("[%s/%s] 扫描闲置 EIP 失败: %v", gRemark, g.RegionID, eErr))
		} else {
			for _, eip := range eips {
				// Alibaba Cloud charges ~0.005 USD/h (~$3.6/mo) or ~0.02 CNY/h (~¥14.4/mo) for idle EIPs.
				est := 3.60
				if curr == "CNY" {
					est = 14.40
				}
				blocked := ""
				canClean := true
				if eip.DeletionProtection {
					canClean = false
					blocked = "已开启删除保护，需先在阿里云控制台关闭"
				} else if keptEIPs[eip.AllocationID] {
					canClean = false
					blocked = "正被「换 EIP 向导」保留，请在换 IP 抽屉中释放"
				}
				items = append(items, OrphanAuditItem{
					Kind:              "idle_eip",
					ResourceID:        eip.AllocationID,
					Name:              fallback(eip.IPAddress, eip.AllocationID),
					GroupKey:          g.GroupKey,
					GroupRemark:       gRemark,
					RegionID:          g.RegionID,
					SiteType:          normSite,
					Currency:          curr,
					Detail:            fmt.Sprintf("未绑定闲置 EIP（持续扣保有费） · %s · %s Mbps", fallback(eip.InternetChargeType, "按量"), fallback(eip.Bandwidth, "-")),
					CreatedAt:         eip.AllocationTime,
					EstMonthlyWaste:   est,
					CanCleanup:        canClean,
					CleanupLabel:      "释放闲置 EIP",
					CleanupBlockedMsg: blocked,
				})
			}
		}

		// Unattached Disks
		diskCtx, cancelDisk := context.WithTimeout(r.Context(), 8*time.Second)
		disks, dErr := orphanClient.DescribeAvailableDisks(diskCtx, g.RegionID)
		cancelDisk()
		if dErr != nil {
			warnings = append(warnings, fmt.Sprintf("[%s/%s] 扫描未挂载云盘失败: %v", gRemark, g.RegionID, dErr))
		} else {
			for _, d := range disks {
				size := max(20, d.SizeGiB)
				// Rough monthly storage estimate: ~$0.05/GiB/mo international, ~¥0.35/GiB/mo china.
				est := float64(size) * 0.05
				if curr == "CNY" {
					est = float64(size) * 0.35
				}
				items = append(items, OrphanAuditItem{
					Kind:            "unattached_disk",
					ResourceID:      d.DiskID,
					Name:            fallback(d.DiskName, d.DiskID),
					GroupKey:        g.GroupKey,
					GroupRemark:     gRemark,
					RegionID:        g.RegionID,
					SiteType:        normSite,
					Currency:        curr,
					Detail:          fmt.Sprintf("未挂载独立云盘 · %d GiB · %s", d.SizeGiB, fallback(d.Category, "cloud_disk")),
					CreatedAt:       fallback(d.DetachedTime, d.CreationTime),
					EstMonthlyWaste: est,
					CanCleanup:      true,
					CleanupLabel:    "删除未挂载云盘",
				})
			}
		}

		// Orphan Snapshots
		snapCtx, cancelSnap := context.WithTimeout(r.Context(), 8*time.Second)
		snaps, sErr := orphanClient.DescribeOrphanSnapshots(snapCtx, g.RegionID)
		cancelSnap()
		if sErr != nil {
			warnings = append(warnings, fmt.Sprintf("[%s/%s] 扫描快照失败: %v", gRemark, g.RegionID, sErr))
		} else {
			for _, sn := range snaps {
				size := max(1, sn.SourceDiskSize)
				est := float64(size) * 0.015
				if curr == "CNY" {
					est = float64(size) * 0.12
				}
				ageHint := ""
				if t, err := time.Parse(time.RFC3339, sn.CreationTime); err == nil {
					days := int(now.Sub(t).Hours() / 24)
					if days >= 0 {
						ageHint = fmt.Sprintf(" · 已存留 %d 天", days)
					}
				}
				items = append(items, OrphanAuditItem{
					Kind:            "old_snapshot",
					ResourceID:      sn.SnapshotID,
					Name:            fallback(sn.SnapshotName, sn.SnapshotID),
					GroupKey:        g.GroupKey,
					GroupRemark:     gRemark,
					RegionID:        g.RegionID,
					SiteType:        normSite,
					Currency:        curr,
					Detail:          fmt.Sprintf("非镜像关联快照 · 源盘 %d GiB%s", sn.SourceDiskSize, ageHint),
					CreatedAt:       sn.CreationTime,
					EstMonthlyWaste: est,
					CanCleanup:      true,
					CleanupLabel:    "删除快照",
				})
			}
		}
	}

	wasteByCurrency := map[string]float64{}
	for _, it := range items {
		wasteByCurrency[it.Currency] += it.EstMonthlyWaste
	}

	s.json(w, http.StatusOK, map[string]any{
		"success":         true,
		"scannedAt":       now.Unix(),
		"count":           len(items),
		"items":           items,
		"wasteByCurrency": wasteByCurrency,
		"warnings":        warnings,
	})
}

func (s *Server) cleanupOrphanResource(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止云端资源清理操作")
		return
	}
	kind := strings.TrimSpace(stringValue(data["kind"]))
	resourceID := strings.TrimSpace(stringValue(data["resourceId"]))
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	regionID := strings.TrimSpace(stringValue(data["regionId"]))
	accountID := int64(number(data["accountId"], 0))

	if kind == "keep_charging_stopped" {
		if accountID <= 0 {
			s.error(w, http.StatusBadRequest, "缺少实例 ID")
			return
		}
		acc, err := s.Store.Account(accountID, false)
		if err != nil || acc == nil {
			s.error(w, http.StatusNotFound, "实例不存在")
			return
		}
		if strings.HasPrefix(acc.SpotStrategy, "Spot") {
			s.error(w, http.StatusBadRequest, "抢占式实例不支持 StopCharging 省钱停机")
			return
		}
		if err := s.Store.SetPreferredStopMode(acc.ID, "StopCharging"); err != nil {
			s.error(w, http.StatusInternalServerError, err.Error())
			return
		}
		// Only update preference here — never stop a Running instance unexpectedly from an audit action.
		msg := fmt.Sprintf("已为实例 %s 设置 StopCharging 省钱停机偏好（下次停机自动生效；若该实例当前已处于普通停机，可开机后再停机一次即可切换为节省停机）", fallback(acc.InstanceName, acc.InstanceID))
		if acc.InstanceStatus == "Running" {
			msg = fmt.Sprintf("已为运行中的实例 %s 更新停机偏好为 StopCharging（未打断当前运行业务，下次停机时将自动节省停机）", fallback(acc.InstanceName, acc.InstanceID))
		}
		s.Store.AddLog("info", "隐形扣费清理："+msg)
		s.json(w, http.StatusOK, map[string]any{"success": true, "message": msg})
		return
	}

	if resourceID == "" || groupKey == "" || regionID == "" {
		s.error(w, http.StatusBadRequest, "缺少清理目标参数（resourceId / groupKey / regionId）")
		return
	}
	if !app.ValidRegionID(regionID) {
		s.error(w, http.StatusBadRequest, "地域 ID 格式无效")
		return
	}
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取账号组失败")
		return
	}
	var group *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == groupKey {
			group = &groups[i]
			break
		}
	}
	if group == nil {
		s.error(w, http.StatusNotFound, "账号组不存在")
		return
	}
	if !strings.EqualFold(regionID, group.RegionID) {
		s.error(w, http.StatusBadRequest, "目标地域与所选账号组地域不一致")
		return
	}
	regionID = group.RegionID
	client := s.Cloud
	if s.CloudFactory != nil {
		client = s.CloudFactory(app.Account{
			AccessKeyID:     group.AccessKeyID,
			AccessKeySecret: group.AccessKeySecret,
			RegionID:        regionID,
			SiteType:        group.SiteType,
		})
	}
	if client == nil {
		s.cloudUnavailable(w)
		return
	}

	reqCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch kind {
	case "idle_eip":
		if repls, rErr := s.Store.ListActiveOrKeptEIPReplacements(); rErr == nil {
			for _, repl := range repls {
				if repl.OldAllocationID == resourceID || repl.NewAllocationID == resourceID {
					s.error(w, http.StatusConflict, "该 EIP 正被换 IP 任务保留或使用中，已禁止误释放")
					return
				}
			}
		}
		// Re-verify EIP is still Available and not deletion-protected before releasing.
		if oc, ok := client.(cloud.OrphanResourceClient); ok {
			avail, vErr := oc.DescribeAvailableEIPs(reqCtx, regionID)
			if vErr != nil {
				s.error(w, http.StatusBadRequest, "释放前复核 EIP 状态失败: "+vErr.Error())
				return
			}
			matched := false
			for _, e := range avail {
				if e.AllocationID == resourceID {
					if e.DeletionProtection {
						s.error(w, http.StatusConflict, "该 EIP 已开启删除保护，已取消释放")
						return
					}
					matched = true
					break
				}
			}
			if !matched {
				s.error(w, http.StatusConflict, "该 EIP 已不再处于未绑定闲置状态，已取消释放")
				return
			}
		}
		if err := client.ReleaseEIP(reqCtx, regionID, resourceID); err != nil {
			s.error(w, http.StatusBadRequest, "释放闲置 EIP 失败: "+err.Error())
			return
		}
		s.Store.AddLog("info", fmt.Sprintf("隐形扣费清理：已释放闲置 EIP %s (%s)", resourceID, regionID))
		s.json(w, http.StatusOK, map[string]any{"success": true, "message": "已成功释放闲置 EIP " + resourceID})
	case "unattached_disk":
		oc, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			s.error(w, http.StatusServiceUnavailable, "当前云客户端不支持删除云盘")
			return
		}
		if err := oc.DeleteDisk(reqCtx, regionID, resourceID); err != nil {
			s.error(w, http.StatusBadRequest, "删除未挂载云盘失败: "+err.Error())
			return
		}
		s.Store.AddLog("info", fmt.Sprintf("隐形扣费清理：已删除未挂载云盘 %s (%s)", resourceID, regionID))
		s.json(w, http.StatusOK, map[string]any{"success": true, "message": "已成功删除未挂载云盘 " + resourceID})
	case "old_snapshot":
		oc, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			s.error(w, http.StatusServiceUnavailable, "当前云客户端不支持删除快照")
			return
		}
		if err := oc.DeleteSnapshot(reqCtx, regionID, resourceID); err != nil {
			s.error(w, http.StatusBadRequest, "删除快照失败: "+err.Error())
			return
		}
		s.Store.AddLog("info", fmt.Sprintf("隐形扣费清理：已删除快照 %s (%s)", resourceID, regionID))
		s.json(w, http.StatusOK, map[string]any{"success": true, "message": "已成功删除快照 " + resourceID})
	default:
		s.error(w, http.StatusBadRequest, "不支持的资源清理类型: "+kind)
	}
}
