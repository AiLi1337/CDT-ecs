package worker

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type OrphanAuditItem struct {
	Kind              string  `json:"kind"` // idle_eip | unattached_disk | old_snapshot | keep_charging_stopped
	GroupKey          string  `json:"groupKey"`
	GroupRemark       string  `json:"groupRemark"`
	RegionID          string  `json:"regionId"`
	SiteType          string  `json:"siteType"`
	ResourceID        string  `json:"resourceId"`
	AccountID         int64   `json:"accountId,omitempty"`
	Name              string  `json:"name"`
	Detail            string  `json:"detail"`
	EstMonthlyWaste   float64 `json:"estMonthlyWaste"`
	Currency          string  `json:"currency"`
	CanCleanup        bool    `json:"canCleanup"`
	CleanupLabel      string  `json:"cleanupLabel"`
	CleanupBlockedMsg string  `json:"cleanupBlockedMsg,omitempty"`
}

type OrphanScanResult struct {
	Items           []OrphanAuditItem  `json:"items"`
	WasteByCurrency map[string]float64 `json:"wasteByCurrency"`
	Warnings        []string           `json:"warnings"`
	ScannedAt       int64              `json:"scannedAt"`
}

type OrphanCleanupRequest struct {
	Kind       string `json:"kind"`
	GroupKey   string `json:"groupKey"`
	RegionID   string `json:"regionId"`
	ResourceID string `json:"resourceId"`
	AccountID  int64  `json:"accountId"`
}

// ScanOrphanResources scans all configured accounts for idle EIPs, unattached disks,
// orphan snapshots, and KeepCharging stopped ECS instances, deduplicating by Owner|RegionID.
func ScanOrphanResources(ctx context.Context, st *store.Store, fixedCloud cloud.Client, factory func(app.AccountGroup) cloud.Client) (*OrphanScanResult, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	groups, err := st.LoadGroups()
	if err != nil {
		return nil, err
	}
	accounts, _ := st.LoadAccounts(false)

	keptEIPs := map[string]bool{}
	if repls, rErr := st.ListActiveOrKeptEIPReplacements(); rErr == nil {
		for _, r := range repls {
			if r.OldAllocationID != "" {
				keptEIPs[r.OldAllocationID] = true
			}
			if r.NewAllocationID != "" {
				keptEIPs[r.NewAllocationID] = true
			}
		}
	}

	items := make([]OrphanAuditItem, 0)
	warnings := make([]string, 0)
	wasteByCur := map[string]float64{}

	// 1. Check stopped ECS instances still in KeepCharging mode.
	for _, a := range accounts {
		if !strings.EqualFold(a.InstanceStatus, "Stopped") {
			continue
		}
		if strings.EqualFold(a.StoppedMode, "KeepCharging") || (a.StoppedMode == "" && !strings.EqualFold(a.PreferredStopMode, "StopCharging")) {
			if strings.EqualFold(a.InstanceChargeType, "PrePaid") {
				continue
			}
			isSpot := strings.HasPrefix(a.SpotStrategy, "Spot")
			cur := "CNY"
			est := 35.0
			if app.NormalizeSiteType(a.SiteType) == "international" {
				cur = "USD"
				est = 5.0
			}
			name := strings.TrimSpace(a.InstanceName)
			if name == "" {
				name = a.InstanceID
			}
			blocked := ""
			if isSpot {
				blocked = "抢占式实例不支持阿里云 StopCharging 省钱停机"
			}
			items = append(items, OrphanAuditItem{
				Kind:              "keep_charging_stopped",
				GroupKey:          a.GroupKey,
				GroupRemark:       a.Remark,
				RegionID:          a.RegionID,
				SiteType:          a.SiteType,
				ResourceID:        a.InstanceID,
				AccountID:         a.ID,
				Name:              name,
				Detail:            "实例已停机但处于普通停机（KeepCharging），vCPU 与内存仍在持续计费",
				EstMonthlyWaste:   est,
				Currency:          cur,
				CanCleanup:        !isSpot,
				CleanupLabel:      "改为节省停机",
				CleanupBlockedMsg: blocked,
			})
			wasteByCur[cur] += est
		}
	}

	// 2. Scan cloud regions deduplicated by Owner|RegionID (falls back to AK|RegionID).
	seenScan := map[string]bool{}
	for _, g := range groups {
		if ctx.Err() != nil {
			break
		}
		if g.AccessKeyID == "" || g.RegionID == "" {
			continue
		}
		owner := st.Owner(g.AccessKeyID)
		dedupKey := g.AccessKeyID + "|" + g.RegionID
		if owner != "" {
			dedupKey = "owner:" + owner + "|" + g.RegionID
		}
		if seenScan[dedupKey] {
			continue
		}
		seenScan[dedupKey] = true

		var client cloud.Client
		if factory != nil {
			client = factory(g)
		} else if fixedCloud != nil {
			client = fixedCloud
		} else {
			client = cloud.NewRPCService(g.AccessKeyID, g.AccessKeySecret, g.RegionID).WithSite(g.SiteType)
		}
		orphanCli, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			continue
		}

		cur := "CNY"
		eipMonthCost := 14.4
		diskPerGiB := 0.30
		snapPerGiB := 0.12
		if app.NormalizeSiteType(g.SiteType) == "international" {
			cur = "USD"
			eipMonthCost = 2.16
			diskPerGiB = 0.045
			snapPerGiB = 0.018
		}
		gLabel := strings.TrimSpace(g.Remark)
		if gLabel == "" {
			gLabel = g.RegionID
		}

		scanCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		eips, eErr := orphanCli.DescribeAvailableEIPs(scanCtx, g.RegionID)
		cancel()
		if eErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s) 扫描闲置 EIP 失败: %v", gLabel, g.RegionID, eErr))
		} else {
			for _, e := range eips {
				canDel := true
				blockMsg := ""
				switch {
				case keptEIPs[e.AllocationID]:
					canDel = false
					blockMsg = "处于换 IP 保留回退流程中，请在换 IP 卡片内操作"
				case e.DeletionProtection:
					canDel = false
					blockMsg = "已开启删除保护，请先在阿里云控制台关闭"
				case strings.EqualFold(e.ChargeType, "PrePaid"):
					canDel = false
					blockMsg = "包年包月 EIP，不支持直接释放（需前往费用中心退订）"
				case e.BandwidthPackageID != "":
					canDel = false
					blockMsg = fmt.Sprintf("仍挂载在共享带宽包 %s 中，需先移出带宽包后再释放", e.BandwidthPackageID)
				}
				items = append(items, OrphanAuditItem{
					Kind:              "idle_eip",
					GroupKey:          g.GroupKey,
					GroupRemark:       gLabel,
					RegionID:          g.RegionID,
					SiteType:          g.SiteType,
					ResourceID:        e.AllocationID,
					Name:              e.IPAddress,
					Detail:            fmt.Sprintf("未绑定实例的闲置 EIP (%s, %s Mbps)", e.AllocationID, e.Bandwidth),
					EstMonthlyWaste:   eipMonthCost,
					Currency:          cur,
					CanCleanup:        canDel,
					CleanupLabel:      "安全释放 EIP",
					CleanupBlockedMsg: blockMsg,
				})
				wasteByCur[cur] += eipMonthCost
			}
		}

		scanCtx2, cancel2 := context.WithTimeout(ctx, 10*time.Second)
		disks, dErr := orphanCli.DescribeAvailableDisks(scanCtx2, g.RegionID)
		cancel2()
		if dErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s) 扫描未挂载云盘失败: %v", gLabel, g.RegionID, dErr))
		} else {
			for _, d := range disks {
				est := math.Round(float64(max(d.SizeGiB, 20))*diskPerGiB*100) / 100
				name := strings.TrimSpace(d.DiskName)
				if name == "" {
					name = d.DiskID
				}
				canDel := true
				blockMsg := ""
				switch {
				case strings.EqualFold(d.ChargeType, "PrePaid"):
					canDel = false
					blockMsg = "包年包月云盘不支持 API 直接删除，请前往阿里云费用中心退订"
				case !d.Portable:
					canDel = false
					blockMsg = "非独立可卸载云盘，无法直接删除"
				case strings.EqualFold(d.Type, "system"):
					canDel = false
					blockMsg = "系统盘类型请先核对关联实例后再手动处理"
				}
				items = append(items, OrphanAuditItem{
					Kind:              "unattached_disk",
					GroupKey:          g.GroupKey,
					GroupRemark:       gLabel,
					RegionID:          g.RegionID,
					SiteType:          g.SiteType,
					ResourceID:        d.DiskID,
					Name:              name,
					Detail:            fmt.Sprintf("未挂载云盘 (%d GiB %s, %s)", d.SizeGiB, d.Category, d.Type),
					EstMonthlyWaste:   est,
					Currency:          cur,
					CanCleanup:        canDel,
					CleanupLabel:      "删除闲置云盘",
					CleanupBlockedMsg: blockMsg,
				})
				wasteByCur[cur] += est
			}
		}

		scanCtx3, cancel3 := context.WithTimeout(ctx, 10*time.Second)
		snaps, sErr := orphanCli.DescribeOrphanSnapshots(scanCtx3, g.RegionID)
		cancel3()
		if sErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s) 扫描孤儿快照失败: %v", gLabel, g.RegionID, sErr))
		} else {
			for _, sn := range snaps {
				est := math.Round(float64(max(sn.SourceDiskSize, 20))*snapPerGiB*100) / 100
				name := strings.TrimSpace(sn.SnapshotName)
				if name == "" {
					name = sn.SnapshotID
				}
				canDel := true
				blockMsg := ""
				detail := fmt.Sprintf("非镜像快照 (%d GiB, 创建于 %s)", sn.SourceDiskSize, sn.CreationTime)
				if sn.Usage == "disk" {
					canDel = false
					blockMsg = "该快照已用于创建云盘，强制删除会影响云盘回滚，建议在控制台确认"
				} else if sn.Category == "archive" {
					detail += " · 归档快照（未满60天删除可能收提前删除费）"
				}
				if sn.RetentionDays > 0 {
					detail += fmt.Sprintf(" · %d天自动过期", sn.RetentionDays)
				}
				items = append(items, OrphanAuditItem{
					Kind:              "old_snapshot",
					GroupKey:          g.GroupKey,
					GroupRemark:       gLabel,
					RegionID:          g.RegionID,
					SiteType:          g.SiteType,
					ResourceID:        sn.SnapshotID,
					Name:              name,
					Detail:            detail,
					EstMonthlyWaste:   est,
					Currency:          cur,
					CanCleanup:        canDel,
					CleanupLabel:      "删除孤儿快照",
					CleanupBlockedMsg: blockMsg,
				})
				wasteByCur[cur] += est
			}
		}
	}

	for k, v := range wasteByCur {
		wasteByCur[k] = math.Round(v*100) / 100
	}
	return &OrphanScanResult{
		Items:           items,
		WasteByCurrency: wasteByCur,
		Warnings:        warnings,
		ScannedAt:       time.Now().Unix(),
	}, nil
}

// CleanupOrphanResource safely cleans a single verified orphan item with pre-delete cloud verification.
func CleanupOrphanResource(ctx context.Context, st *store.Store, fixedCloud cloud.Client, factory func(app.AccountGroup) cloud.Client, req OrphanCleanupRequest) (string, error) {
	if st == nil {
		return "", fmt.Errorf("store is nil")
	}
	if st.GetSetting("dry_run", "0") == "1" {
		return "", fmt.Errorf("当前处于演练模式，未执行真实清理操作")
	}
	kind := strings.TrimSpace(req.Kind)
	resID := strings.TrimSpace(req.ResourceID)
	regionID := strings.TrimSpace(req.RegionID)
	if kind == "" || resID == "" {
		return "", fmt.Errorf("缺少清理参数")
	}

	if kind == "keep_charging_stopped" {
		if req.AccountID <= 0 {
			return "", fmt.Errorf("缺少实例账号 ID")
		}
		acc, err := st.Account(req.AccountID, false)
		if err != nil || acc == nil {
			return "", fmt.Errorf("实例不存在")
		}
		if strings.HasPrefix(acc.SpotStrategy, "Spot") {
			return "", fmt.Errorf("抢占式实例不支持 StopCharging 省钱停机")
		}
		if err := st.SetPreferredStopMode(acc.ID, "StopCharging"); err != nil {
			return "", err
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已将实例 %s 停机偏好设为 StopCharging（下次停机生效；当前已停机实例请先开机再省钱停机）", acc.InstanceID))
		return "已将实例停机偏好设为 StopCharging（节省停机）", nil
	}

	groups, _ := st.LoadGroups()
	var targetGroup *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == req.GroupKey {
			g := groups[i]
			targetGroup = &g
			break
		}
	}
	if targetGroup == nil {
		return "", fmt.Errorf("未找到对应的云账号组")
	}
	if regionID == "" {
		regionID = targetGroup.RegionID
	}
	if regionID != targetGroup.RegionID {
		return "", fmt.Errorf("目标地域与账号组不匹配")
	}

	var client cloud.Client
	if factory != nil {
		client = factory(*targetGroup)
	} else if fixedCloud != nil {
		client = fixedCloud
	} else {
		client = cloud.NewRPCService(targetGroup.AccessKeyID, targetGroup.AccessKeySecret, targetGroup.RegionID).WithSite(targetGroup.SiteType)
	}

	cleanCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	switch kind {
	case "idle_eip":
		if repls, err := st.ListActiveOrKeptEIPReplacements(); err == nil {
			for _, r := range repls {
				if r.OldAllocationID == resID || r.NewAllocationID == resID {
					return "", fmt.Errorf("该 EIP 处于换 IP 保留回退流程中，禁止直接释放")
				}
			}
		}
		if svc, ok := client.(*cloud.Service); ok {
			e, found, err := svc.DescribeEIPByID(cleanCtx, regionID, resID)
			if err != nil {
				return "", fmt.Errorf("释放前核对 EIP 状态失败: %v", err)
			}
			if !found || e == nil {
				return "", fmt.Errorf("该 EIP 已绑定实例或已被释放，取消操作")
			}
			if e.DeletionProtection {
				return "", fmt.Errorf("该 EIP 已开启删除保护，无法释放")
			}
			if strings.EqualFold(e.ChargeType, "PrePaid") || e.BandwidthPackageID != "" {
				return "", fmt.Errorf("该 EIP 为包年包月或仍在共享带宽包内，不可直接释放")
			}
		} else if oCli, ok := client.(cloud.OrphanResourceClient); ok {
			eips, err := oCli.DescribeAvailableEIPs(cleanCtx, regionID)
			if err != nil {
				return "", fmt.Errorf("释放前核对 EIP 状态失败: %v", err)
			}
			found := false
			for _, e := range eips {
				if e.AllocationID == resID {
					if e.DeletionProtection {
						return "", fmt.Errorf("该 EIP 已开启删除保护，无法释放")
					}
					found = true
					break
				}
			}
			if !found {
				return "", fmt.Errorf("该 EIP 已绑定实例或已被释放，取消操作")
			}
		}
		if err := client.ReleaseEIP(cleanCtx, regionID, resID); err != nil {
			return "", fmt.Errorf("释放闲置 EIP 失败: %v", err)
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已安全释放闲置 EIP %s (%s)", resID, regionID))
		return "闲置 EIP 已安全释放", nil

	case "unattached_disk":
		if svc, ok := client.(*cloud.Service); ok {
			d, found, err := svc.DescribeDiskByID(cleanCtx, regionID, resID)
			if err != nil {
				return "", fmt.Errorf("删除前核对云盘状态失败: %v", err)
			}
			if !found || d == nil {
				return "", fmt.Errorf("该云盘已挂载实例或不存在，取消删除")
			}
			if strings.EqualFold(d.ChargeType, "PrePaid") || !d.Portable || strings.EqualFold(d.Type, "system") {
				return "", fmt.Errorf("该云盘为包年包月、系统盘或不可独立删除")
			}
		}
		oCli, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			return "", fmt.Errorf("当前云客户端不支持删除云盘")
		}
		if err := oCli.DeleteDisk(cleanCtx, regionID, resID); err != nil {
			return "", fmt.Errorf("删除闲置云盘失败: %v", err)
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已删除未挂载独立云盘 %s (%s)", resID, regionID))
		return "闲置云盘已安全删除", nil

	case "old_snapshot":
		if svc, ok := client.(*cloud.Service); ok {
			sn, found, err := svc.DescribeSnapshotByID(cleanCtx, regionID, resID)
			if err != nil {
				return "", fmt.Errorf("删除前核对快照状态失败: %v", err)
			}
			if !found || sn == nil {
				return "", fmt.Errorf("该快照已不存在")
			}
			if sn.Usage == "image" || sn.Usage == "image_disk" || sn.Usage == "disk" {
				return "", fmt.Errorf("该快照正在被镜像或云盘引用 (%s)，禁止删除", sn.Usage)
			}
		}
		oCli, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			return "", fmt.Errorf("当前云客户端不支持删除快照")
		}
		if err := oCli.DeleteSnapshot(cleanCtx, regionID, resID); err != nil {
			return "", fmt.Errorf("删除孤儿快照失败: %v", err)
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已删除孤儿快照 %s (%s)", resID, regionID))
		return "孤儿快照已安全删除", nil
	default:
		return "", fmt.Errorf("不支持的清理类型")
	}
}
