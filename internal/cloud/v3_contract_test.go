package cloud

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newMockRPCService(t *testing.T, handler http.HandlerFunc) (*Service, func()) {
	t.Helper()
	ts := httptest.NewServer(handler)
	svc := NewRPCService("LTAI5tTestContract00", "SecretContractTest00", "ap-southeast-1")
	for _, cli := range []*RPCClient{svc.ECS, svc.VPC, svc.EIP, svc.CMS, svc.CDT, svc.BSS} {
		cli.Endpoint = ts.URL + "/"
		cli.HTTPClient = ts.Client()
	}
	return svc, ts.Close
}

func TestV3CloudContractsAndFixes(t *testing.T) {
	var throttledOnce atomic.Int32
	var sawRunCommandPost atomic.Bool
	var sawPasswordPost atomic.Bool

	svc, closeFn := newMockRPCService(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		params := r.URL.Query()
		if r.Method == http.MethodPost {
			params = r.PostForm
		}
		action := params.Get("Action")
		w.Header().Set("Content-Type", "application/json")
		write := func(status int, payload any) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(payload)
		}

		switch action {
		case "QueryAccountBalance":
			// Real Alibaba Cloud returns comma-formatted numbers >= 1,000.
			write(200, map[string]any{
				"Code":    "Success",
				"Success": true,
				"Data": map[string]any{
					"AvailableAmount": "1,234.56",
					"Currency":        "USD",
				},
			})
		case "DescribeInstanceBill":
			// Real DescribeInstanceBill uses Data.Items (array), not Data.Items.Item.
			if params.Get("NextToken") == "" {
				write(200, map[string]any{
					"Code":    "Success",
					"Success": true,
					"Data": map[string]any{
						"NextToken": "tok-page-2",
						"Items": []any{
							map[string]any{"PretaxAmount": 1.25},
							map[string]any{"PretaxAmount": "2.50"},
						},
					},
				})
			} else {
				write(200, map[string]any{
					"Code":    "Success",
					"Success": true,
					"Data": map[string]any{
						"NextToken": "",
						"Items": []any{
							map[string]any{"PretaxAmount": 0.75},
						},
					},
				})
			}
		case "QueryCashCoupons":
			if params.Get("EffectiveOrNot") != "true" {
				t.Errorf("expected EffectiveOrNot=true, got %q", params.Get("EffectiveOrNot"))
			}
			write(200, map[string]any{
				"Code":    "Success",
				"Success": true,
				"Data": map[string]any{
					"CashCoupon": []any{
						map[string]any{
							"CashCouponId":       100881234,
							"CashCouponNo":       "Q-demo-coupon-01",
							"NominalValue":       "300.00",
							"Balance":            "1,024.50",
							"Status":             "Available",
							"EffectiveTime":      "2026-01-01T00:00:00Z",
							"ExpiryTime":         "2026-12-31T23:59:59Z",
							"ApplicableProducts": "General",
						},
					},
				},
			})
		case "QueryResourcePackageInstances":
			write(200, map[string]any{
				"Code":    "Success",
				"Success": true,
				"Total":   1,
				"Data": map[string]any{
					"PageNum":    "1",
					"PageSize":   "100",
					"TotalCount": "1",
					"Instances": map[string]any{
						"Instance": []any{
							map[string]any{
								"InstanceId":          "CDTBAG-intl-01",
								"CommodityCode":       "cdt_pack",
								"PackageType":         "FPT_cdt_100G",
								"Region":              "ap-southeast-1",
								"Status":              "Available",
								"TotalAmount":         "100.000",
								"TotalAmountUnit":     "GB",
								"RemainingAmount":     "42.500",
								"RemainingAmountUnit": "GB",
								"ExpiryTime":          "2027-01-15T00:00:00Z",
								"ApplicableProducts": map[string]any{
									"Product": []any{`{"Product":["cdt","ecs"]}`},
								},
							},
						},
					},
				},
			})
		case "DescribeInstanceHistoryEvents":
			if params.Get("InstanceEventCycleStatus.1") != "Scheduled" || params.Get("InstanceEventCycleStatus.2") != "Inquiring" {
				t.Errorf("missing active cycle status filters: %v", params)
			}
			write(200, map[string]any{
				"RequestId": "req-ev-1",
				"InstanceSystemEventSet": map[string]any{
					"InstanceSystemEventType": []any{
						map[string]any{
							"EventId":          "e-maint-01",
							"InstanceId":       "i-demo-01",
							"EventType":        map[string]any{"Code": 1, "Name": "SystemMaintenance.Reboot"},
							"EventCycleStatus": map[string]any{"Code": 1, "Name": "Scheduled"},
							"NotBefore":        "2026-12-25T02:00:00Z",
							"Reason":           "Host maintenance",
						},
					},
				},
			})
		case "DescribeSpotPriceHistory":
			if throttledOnce.Add(1) == 1 {
				write(429, map[string]any{"Code": "TooManyRequests", "Message": "throttled"})
				return
			}
			write(200, map[string]any{
				"Currency":   "USD",
				"NextOffset": 0,
				"SpotPrices": map[string]any{
					"SpotPriceType": []any{
						map[string]any{
							"ZoneId":       "ap-southeast-1a",
							"InstanceType": "ecs.e-c1m1.large",
							"NetworkType":  "vpc",
							"Timestamp":    "2026-12-19T08:00:00Z",
							"OriginPrice":  0.040,
							"SpotPrice":    0.008,
						},
					},
				},
			})
		case "DescribePrice":
			if params.Get("SystemDisk.PerformanceLevel") != "" && params.Get("SystemDisk.Category") != "cloud_essd" {
				t.Errorf("unexpected PerformanceLevel for non-essd disk")
			}
			write(200, map[string]any{
				"PriceInfo": map[string]any{
					"Price": map[string]any{
						"Currency":      "USD",
						"OriginalPrice": 0.050,
						"DiscountPrice": 0.010,
						"TradePrice":    0.040,
						"DetailInfos": map[string]any{
							"DetailInfo": []any{
								map[string]any{"Resource": "instanceType", "OriginalPrice": 0.040, "DiscountPrice": 0.010, "TradePrice": 0.030},
								map[string]any{"Resource": "systemDisk", "OriginalPrice": 0.010, "DiscountPrice": 0.0, "TradePrice": 0.010},
							},
						},
					},
				},
			})
		case "DescribeSecurityGroupAttribute":
			write(200, map[string]any{
				"SecurityGroupId": "sg-demo-1",
				"Permissions": map[string]any{
					"Permission": []any{
						map[string]any{
							"SecurityGroupRuleId": "sgr-rule-22",
							"Direction":           "ingress",
							"IpProtocol":          "TCP",
							"PortRange":           "22/22",
							"Policy":              "Accept",
							"Priority":            "1",
							"SourceCidrIp":        "0.0.0.0/0",
						},
					},
				},
			})
		case "AuthorizeSecurityGroup", "RevokeSecurityGroup":
			if action == "RevokeSecurityGroup" && params.Get("SecurityGroupRuleId.1") != "sgr-rule-22" {
				t.Errorf("expected SecurityGroupRuleId.1=sgr-rule-22, got %q", params.Get("SecurityGroupRuleId.1"))
			}
			write(200, map[string]any{"RequestId": "req-sg-ok"})
		case "ModifyInstanceAttribute":
			if params.Get("Password") != "" && r.Method == http.MethodPost {
				sawPasswordPost.Store(true)
			}
			write(200, map[string]any{"RequestId": "req-mod-ok"})
		case "ModifyInstanceAutoReleaseTime":
			write(200, map[string]any{"RequestId": "req-ar-ok"})
		case "CreateSnapshot":
			if params.Get("RetentionDays") != "3" {
				t.Errorf("expected RetentionDays=3, got %q", params.Get("RetentionDays"))
			}
			write(200, map[string]any{"RequestId": "req-snap-1", "SnapshotId": "s-demo-99"})
		case "DescribeSnapshots":
			write(200, map[string]any{
				"Snapshots": map[string]any{
					"Snapshot": []any{
						map[string]any{"SnapshotId": "s-img-disk", "Usage": "image_disk", "SourceDiskSize": "40", "Status": "accomplished"},
						map[string]any{"SnapshotId": "s-orphan-1", "Usage": "none", "SourceDiskSize": "20", "Status": "accomplished", "Category": "standard", "RetentionDays": 3},
					},
				},
			})
		case "ResetDisk":
			write(200, map[string]any{"RequestId": "req-reset-ok"})
		case "ReplaceSystemDisk":
			write(200, map[string]any{"RequestId": "req-rsd-ok", "DiskId": "d-new-sys-01"})
		case "DescribeCloudAssistantStatus":
			write(200, map[string]any{
				"InstanceCloudAssistantStatusSet": map[string]any{
					"InstanceCloudAssistantStatus": []any{
						map[string]any{"InstanceId": "i-demo-01", "CloudAssistantStatus": "true", "CloudAssistantVersion": "2.2.3", "OSType": "Linux"},
					},
				},
			})
		case "RunCommand":
			if r.Method == http.MethodPost {
				sawRunCommandPost.Store(true)
			}
			if params.Get("ContentEncoding") != "Base64" || params.Get("KeepCommand") != "false" {
				t.Errorf("unexpected RunCommand params: %v", params)
			}
			write(200, map[string]any{"RequestId": "req-cmd-1", "InvokeId": "t-inv-01", "CommandId": "c-cmd-01"})
		case "DescribeInvocationResults":
			outB64 := base64.StdEncoding.EncodeToString([]byte("load average: 0.12\n"))
			write(200, map[string]any{
				"Invocation": map[string]any{
					"InvocationResults": map[string]any{
						"InvocationResult": []any{
							map[string]any{
								"InvokeId":         "t-inv-01",
								"InstanceId":       "i-demo-01",
								"InvocationStatus": "Success",
								"ExitCode":         0,
								"Output":           outB64,
								"Dropped":          0,
							},
						},
					},
				},
			})
		case "DescribeMetricLast":
			dp, _ := json.Marshal([]map[string]any{
				{"timestamp": time.Now().UnixMilli(), "instanceId": "i-demo-01", "Average": 23.45, "Maximum": 48.2},
			})
			write(200, map[string]any{
				"Code":       "200",
				"Success":    true,
				"Datapoints": string(dp),
			})
		default:
			write(400, map[string]any{"Code": "UnsupportedAction", "Message": action})
		}
	})
	defer closeFn()

	ctx := context.Background()

	// 1. Comma-formatted balance & Data.Items paginated GetBilling
	bal, cur, err := svc.GetAccountBalance(ctx, "international")
	if err != nil || bal != 1234.56 || cur != "USD" {
		t.Fatalf("GetAccountBalance failed: bal=%v cur=%s err=%v", bal, cur, err)
	}
	_, billTotal, _, err := svc.GetBilling(ctx, "international", "i-demo-01", "2026-12")
	if err != nil || billTotal != 4.50 {
		t.Fatalf("GetBilling failed: total=%v err=%v", billTotal, err)
	}

	// 2. Coupons & Resource Packages
	coupons, err := svc.QueryCashCoupons(ctx, "international")
	if err != nil || len(coupons) != 1 || coupons[0].Balance != 1024.50 {
		t.Fatalf("QueryCashCoupons failed: %+v err=%v", coupons, err)
	}
	pkgs, err := svc.QueryResourcePackageInstances(ctx, "international")
	if err != nil || len(pkgs) != 1 || pkgs[0].RemainingAmount != 42.5 || len(pkgs[0].ApplicableProducts) != 2 {
		t.Fatalf("QueryResourcePackageInstances failed: %+v err=%v", pkgs, err)
	}

	// 3. System Events
	events, err := svc.DescribeInstanceHistoryEvents(ctx, "ap-southeast-1", []string{"i-demo-01"})
	if err != nil || len(events) != 1 || events[0].EventType != "SystemMaintenance.Reboot" {
		t.Fatalf("DescribeInstanceHistoryEvents failed: %+v err=%v", events, err)
	}

	// 4. Spot Price Radar (verifies HTTP 429 retry!) & DescribePrice
	spots, err := svc.DescribeSpotPriceHistory(ctx, "ap-southeast-1", "ecs.e-c1m1.large", "", "linux", 1)
	if err != nil || len(spots) != 1 || spots[0].DiscountPct != 20.0 {
		t.Fatalf("DescribeSpotPriceHistory failed: %+v err=%v", spots, err)
	}
	quote, err := svc.DescribePrice(ctx, PriceQuoteRequest{RegionID: "ap-southeast-1", InstanceType: "ecs.e-c1m1.large", DiskCategory: "cloud_essd_entry", DiskSize: 20})
	if err != nil || quote.TradePrice != 0.04 || len(quote.Details) != 2 {
		t.Fatalf("DescribePrice failed: %+v err=%v", quote, err)
	}

	// 5. Security Group Rules
	rules, err := svc.DescribeSecurityGroupRules(ctx, "ap-southeast-1", "sg-demo-1", "ingress")
	if err != nil || len(rules) != 1 || rules[0].RuleID != "sgr-rule-22" {
		t.Fatalf("DescribeSecurityGroupRules failed: %+v err=%v", rules, err)
	}
	if err := svc.AuthorizeSecurityGroupRules(ctx, "ap-southeast-1", "sg-demo-1", "ingress", []SecurityGroupRuleSpec{
		{IPProtocol: "tcp", PortRange: "22", CIDR: "203.0.113.10", Policy: "accept", Priority: 1, Description: "temp-ssh"},
	}); err != nil {
		t.Fatalf("AuthorizeSecurityGroupRules failed: %v", err)
	}
	if err := svc.RevokeSecurityGroupRuleByIDs(ctx, "ap-southeast-1", "sg-demo-1", "ingress", []string{"sgr-rule-22"}); err != nil {
		t.Fatalf("RevokeSecurityGroupRuleByIDs failed: %v", err)
	}

	// 6. Instance Attr (POST password), AutoRelease, Snapshot (image_disk filter), ResetDisk, ReplaceSystemDisk
	dp := true
	if err := svc.ModifyInstanceAttribute(ctx, "ap-southeast-1", "i-demo-01", ModifyInstanceAttrRequest{
		InstanceName:       "hk-node-1",
		Password:           "StrongPass2026!",
		DeletionProtection: &dp,
	}); err != nil || !sawPasswordPost.Load() {
		t.Fatalf("ModifyInstanceAttribute failed: err=%v post=%v", err, sawPasswordPost.Load())
	}
	futureRelease := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	if err := svc.ModifyInstanceAutoReleaseTime(ctx, "ap-southeast-1", "i-demo-01", futureRelease); err != nil {
		t.Fatalf("ModifyInstanceAutoReleaseTime failed: %v", err)
	}
	if _, err := svc.CreateSnapshot(ctx, "ap-southeast-1", "d-1", "auto-bad", "", 3); err == nil {
		t.Fatal("expected snapshot name starting with auto to be rejected")
	}
	snapID, err := svc.CreateSnapshot(ctx, "ap-southeast-1", "d-1", "pre-upgrade", "safe", 3)
	if err != nil || snapID != "s-demo-99" {
		t.Fatalf("CreateSnapshot failed: id=%s err=%v", snapID, err)
	}
	orphans, err := svc.DescribeOrphanSnapshots(ctx, "ap-southeast-1")
	if err != nil || len(orphans) != 1 || orphans[0].SnapshotID != "s-orphan-1" {
		t.Fatalf("DescribeOrphanSnapshots should skip image_disk: got %+v err=%v", orphans, err)
	}
	if err := svc.ResetDisk(ctx, "ap-southeast-1", "d-1", "s-demo-99"); err != nil {
		t.Fatalf("ResetDisk failed: %v", err)
	}
	newDiskID, err := svc.ReplaceSystemDisk(ctx, "ap-southeast-1", "i-demo-01", ReplaceSystemDiskRequest{ImageID: "debian_12_x64", PasswordInherit: true})
	if err != nil || newDiskID != "d-new-sys-01" {
		t.Fatalf("ReplaceSystemDisk failed: disk=%s err=%v", newDiskID, err)
	}

	// 7. Cloud Assistant (mandatory POST + Base64 decode)
	caList, err := svc.DescribeCloudAssistantStatus(ctx, "ap-southeast-1", []string{"i-demo-01"})
	if err != nil || len(caList) != 1 || !caList[0].Installed {
		t.Fatalf("DescribeCloudAssistantStatus failed: %+v err=%v", caList, err)
	}
	invID, _, err := svc.RunCommand(ctx, "ap-southeast-1", RunCommandRequest{InstanceID: "i-demo-01", Script: "uptime"})
	if err != nil || invID != "t-inv-01" || !sawRunCommandPost.Load() {
		t.Fatalf("RunCommand failed: id=%s post=%v err=%v", invID, sawRunCommandPost.Load(), err)
	}
	invRes, err := svc.DescribeInvocationResults(ctx, "ap-southeast-1", invID, "i-demo-01")
	if err != nil || len(invRes) != 1 || !strings.Contains(invRes[0].Output, "load average") {
		t.Fatalf("DescribeInvocationResults failed: %+v err=%v", invRes, err)
	}

	// 8. CMS DescribeMetricLast
	metrics, err := svc.DescribeMetricLast(ctx, "ap-southeast-1", "CPUUtilization", []string{"i-demo-01"})
	if err != nil || metrics["i-demo-01"].Average == nil || *metrics["i-demo-01"].Average != 23.5 {
		t.Fatalf("DescribeMetricLast failed: %+v err=%v", metrics, err)
	}

	// 9. Instance ExpiredTime parser (no seconds & PostPaid 2099 sentinel)
	preInst := instanceFromMap(map[string]any{
		"InstanceId":         "i-pre-1",
		"InstanceChargeType": "PrePaid",
		"ExpiredTime":        "2027-03-15T16:00Z",
		"DeletionProtection": true,
	})
	if preInst.ExpiredTime != "2027-03-15T16:00:00Z" || !preInst.DeletionProtection {
		t.Fatalf("PrePaid ExpiredTime/DeletionProtection failed: %+v", preInst)
	}
	postInst := instanceFromMap(map[string]any{
		"InstanceId":         "i-post-1",
		"InstanceChargeType": "PostPaid",
		"ExpiredTime":        "2099-12-31T15:59Z",
	})
	if postInst.ExpiredTime != "" {
		t.Fatalf("PostPaid 2099 sentinel must be stripped: %+v", postInst)
	}

	// 10. ModifyBandwidth must NOT silently fall through to ECS native IP when mode==eip & alloc==""
	if err := svc.ModifyBandwidth(ctx, "ap-southeast-1", "i-demo-01", "eip", "", 50); err == nil {
		t.Fatal("expected ModifyBandwidth to reject eip mode with empty AllocationId")
	}

	// 11. RPC Success:false & NotAuthorized / AuthSiteFail error detection
	if !IsPermissionError(&APIError{Code: "NotAuthorized", HTTPStatus: 400}) {
		t.Fatal("NotAuthorized must be classified as permission error")
	}
	if !IsSiteMismatchError(&APIError{Code: "AuthSiteFail", HTTPStatus: 400}) {
		t.Fatal("AuthSiteFail must be classified as site mismatch error")
	}
}

func TestRPCSuccessFalseCheck(t *testing.T) {
	svc, closeFn := newMockRPCService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_ = json.NewEncoder(w).Encode(map[string]any{"Success": false, "Message": "account invalid"})
	})
	defer closeFn()
	if _, _, err := svc.GetAccountBalance(context.Background(), "international"); err == nil {
		t.Fatal("expected Success:false with HTTP 200 to return error")
	}
}
