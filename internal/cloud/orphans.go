package cloud

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type OrphanEIP struct {
	AllocationID       string `json:"allocationId"`
	IPAddress          string `json:"ipAddress"`
	Name               string `json:"name,omitempty"`
	ChargeType         string `json:"chargeType,omitempty"`
	InternetChargeType string `json:"internetChargeType,omitempty"`
	Bandwidth          string `json:"bandwidth,omitempty"`
	BandwidthPackageID string `json:"bandwidthPackageId,omitempty"`
	AllocationTime     string `json:"allocationTime,omitempty"`
	DeletionProtection bool   `json:"deletionProtection,omitempty"`
}

type OrphanDisk struct {
	DiskID       string `json:"diskId"`
	DiskName     string `json:"diskName,omitempty"`
	Category     string `json:"category,omitempty"`
	SizeGiB      int    `json:"sizeGib"`
	Type         string `json:"type,omitempty"` // system | data
	ChargeType   string `json:"chargeType,omitempty"`
	Portable     bool   `json:"portable"`
	CreationTime string `json:"creationTime,omitempty"`
	DetachedTime string `json:"detachedTime,omitempty"`
}

type OrphanSnapshot struct {
	SnapshotID     string `json:"snapshotId"`
	SnapshotName   string `json:"snapshotName,omitempty"`
	SourceDiskID   string `json:"sourceDiskId,omitempty"`
	SourceDiskSize int    `json:"sourceDiskSize"`
	Usage          string `json:"usage,omitempty"`        // none | disk | image | image_disk
	Category       string `json:"category,omitempty"`     // standard | archive
	SnapshotType   string `json:"snapshotType,omitempty"` // user | auto
	RetentionDays  int    `json:"retentionDays,omitempty"`
	CreationTime   string `json:"creationTime,omitempty"`
}

type OrphanResourceClient interface {
	DescribeAvailableEIPs(ctx context.Context, region string) ([]OrphanEIP, error)
	DescribeAvailableDisks(ctx context.Context, region string) ([]OrphanDisk, error)
	DescribeOrphanSnapshots(ctx context.Context, region string) ([]OrphanSnapshot, error)
	DeleteDisk(ctx context.Context, region, diskID string) error
	DeleteSnapshot(ctx context.Context, region, snapshotID string) error
}

func (s *Service) DescribeAvailableEIPs(ctx context.Context, region string) ([]OrphanEIP, error) {
	eip, err := s.eipClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]OrphanEIP, 0)
	for page := 1; page <= 20; page++ {
		data, err := eip.Call(ctx, "DescribeEipAddresses", map[string]string{
			"RegionId":   region,
			"Status":     "Available",
			"PageNumber": strconv.Itoa(page),
			"PageSize":   "100",
		})
		if err != nil {
			return nil, err
		}
		rows := mapsAt(data, "EipAddresses.EipAddress")
		for _, row := range rows {
			allocID := firstString(row, "AllocationId")
			if allocID == "" {
				continue
			}
			// Double-check the EIP is genuinely unattached and not bound to an instance.
			if firstString(row, "InstanceId", "AssociatedInstanceId") != "" {
				continue
			}
			out = append(out, OrphanEIP{
				AllocationID:       allocID,
				IPAddress:          firstString(row, "IpAddress"),
				Name:               firstString(row, "Name"),
				ChargeType:         firstString(row, "ChargeType"),
				InternetChargeType: firstString(row, "InternetChargeType"),
				Bandwidth:          firstString(row, "Bandwidth"),
				BandwidthPackageID: firstString(row, "BandwidthPackageId"),
				AllocationTime:     firstString(row, "AllocationTime"),
				DeletionProtection: strings.EqualFold(firstString(row, "DeletionProtection"), "true"),
			})
		}
		if len(rows) < 100 {
			break
		}
	}
	return out, nil
}

func (s *Service) DescribeAvailableDisks(ctx context.Context, region string) ([]OrphanDisk, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]OrphanDisk, 0)
	nextToken := ""
	for page := 0; page < 20; page++ {
		params := map[string]string{
			"RegionId":   region,
			"Status":     "Available",
			"MaxResults": "100",
		}
		if nextToken != "" {
			params["NextToken"] = nextToken
		}
		data, err := ecs.Call(ctx, "DescribeDisks", params)
		if err != nil {
			return nil, err
		}
		rows := mapsAt(data, "Disks.Disk")
		for _, row := range rows {
			diskID := firstString(row, "DiskId")
			if diskID == "" || firstString(row, "InstanceId") != "" {
				continue
			}
			portable := true
			if rawP, exists := row["Portable"]; exists && rawP != nil {
				portable = boolField(rawP)
			}
			out = append(out, OrphanDisk{
				DiskID:       diskID,
				DiskName:     firstString(row, "DiskName"),
				Category:     firstString(row, "Category"),
				SizeGiB:      intValue(row["Size"]),
				Type:         firstString(row, "Type"),
				ChargeType:   firstString(row, "DiskChargeType"),
				Portable:     portable,
				CreationTime: firstString(row, "CreationTime"),
				DetachedTime: firstString(row, "DetachedTime"),
			})
		}
		nt := firstString(data, "NextToken")
		if nt == "" || nt == nextToken {
			break
		}
		nextToken = nt
	}
	return out, nil
}

func (s *Service) DescribeOrphanSnapshots(ctx context.Context, region string) ([]OrphanSnapshot, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]OrphanSnapshot, 0)
	nextToken := ""
	for page := 0; page < 20; page++ {
		params := map[string]string{
			"RegionId":   region,
			"Status":     "accomplished",
			"MaxResults": "100",
		}
		if nextToken != "" {
			params["NextToken"] = nextToken
		}
		data, err := ecs.Call(ctx, "DescribeSnapshots", params)
		if err != nil {
			return nil, err
		}
		rows := mapsAt(data, "Snapshots.Snapshot")
		for _, row := range rows {
			snapID := firstString(row, "SnapshotId")
			if snapID == "" {
				continue
			}
			usage := strings.ToLower(firstString(row, "Usage"))
			// Official Alibaba Cloud ECS Usage values: image | disk | image_disk | none.
			// Skip snapshots actively backing custom images (image or image_disk).
			if usage == "image" || usage == "image_disk" || usage == "image_and_disk" {
				continue
			}
			out = append(out, OrphanSnapshot{
				SnapshotID:     snapID,
				SnapshotName:   firstString(row, "SnapshotName"),
				SourceDiskID:   firstString(row, "SourceDiskId"),
				SourceDiskSize: intValue(row["SourceDiskSize"]),
				Usage:          usage,
				Category:       strings.ToLower(firstString(row, "Category")),
				SnapshotType:   strings.ToLower(firstString(row, "SnapshotType")),
				RetentionDays:  intValue(row["RetentionDays"]),
				CreationTime:   firstString(row, "CreationTime"),
			})
		}
		nt := firstString(data, "NextToken")
		if nt == "" || nt == nextToken {
			break
		}
		nextToken = nt
	}
	return out, nil
}

func (s *Service) DeleteDisk(ctx context.Context, region, diskID string) error {
	if strings.TrimSpace(diskID) == "" {
		return fmt.Errorf("缺少云盘 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	_, err = ecs.Call(ctx, "DeleteDisk", map[string]string{
		"RegionId": region,
		"DiskId":   strings.TrimSpace(diskID),
	})
	return err
}

func (s *Service) DeleteSnapshot(ctx context.Context, region, snapshotID string) error {
	if strings.TrimSpace(snapshotID) == "" {
		return fmt.Errorf("缺少快照 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	_, err = ecs.Call(ctx, "DeleteSnapshot", map[string]string{
		"RegionId":   region,
		"SnapshotId": strings.TrimSpace(snapshotID),
	})
	return err
}
