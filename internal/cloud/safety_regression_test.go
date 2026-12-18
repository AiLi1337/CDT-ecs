package cloud

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeProvider func(*http.Request) (*http.Response, error)

func (f fakeProvider) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRunInstancesProviderResponse(t *testing.T) {
	httpClient := &http.Client{Transport: fakeProvider(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"RequestId":"r-1","InstanceIdSets":{"InstanceIdSet":["i-test"]}}`))}, nil
	})}
	s := Service{ECS: &RPCClient{Endpoint: "https://example.invalid", AccessKey: "test", Secret: "test", HTTPClient: httpClient}}
	out, err := s.RunInstances(context.Background(), RunRequest{InstanceName: "t"})
	if err != nil || out.InstanceID != "i-test" {
		t.Errorf("official response: got id=%q err=%v, want i-test", out.InstanceID, err)
	}
}

func TestRejectsMaliciousRegionIDAndBlocksCrossHostRedirect(t *testing.T) {
	maliciousRegions := []string{
		"",
		"evil.example/?x=",
		"user@evil.example#",
		"../etc/passwd",
		"CN-HONGKONG",
		"cn hongkong",
	}

	for _, bad := range maliciousRegions {
		var requests atomic.Int32
		rt := fakeProvider(func(r *http.Request) (*http.Response, error) {
			requests.Add(1)
			t.Errorf("unexpected outbound request for malicious region %q: %s", bad, r.URL.String())
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})

		// 1. Malicious region passed to NewRPCService must fail closed before any network I/O.
		svcBadInit := NewRPCService("ak-test", "sk-test", bad)
		for _, c := range []*RPCClient{svcBadInit.ECS, svcBadInit.VPC, svcBadInit.EIP, svcBadInit.CMS, svcBadInit.CDT, svcBadInit.BSS} {
			c.HTTPClient = &http.Client{Transport: rt}
		}
		if _, err := svcBadInit.DescribeRegions(context.Background()); err == nil || !strings.Contains(err.Error(), "无效的阿里云地域标识") {
			t.Fatalf("NewRPCService(%q) DescribeRegions expected invalid region error, got %v", bad, err)
		}
		if _, err := svcBadInit.DescribeInstances(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "无效的阿里云地域标识") {
			t.Fatalf("NewRPCService(%q) DescribeInstances expected invalid region error, got %v", bad, err)
		}

		// 2. Valid NewRPCService called with a malicious region argument must also fail closed.
		svcGoodInit := NewRPCService("ak-test", "sk-test", "cn-hongkong")
		for _, c := range []*RPCClient{svcGoodInit.ECS, svcGoodInit.VPC, svcGoodInit.EIP, svcGoodInit.CMS, svcGoodInit.CDT, svcGoodInit.BSS} {
			c.HTTPClient = &http.Client{Transport: rt}
		}
		if _, err := svcGoodInit.DescribeInstances(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "无效的阿里云地域标识") {
			t.Fatalf("DescribeInstances(%q) expected invalid region error, got %v", bad, err)
		}
		if _, err := svcGoodInit.DescribeInstanceType(context.Background(), bad, "ecs.t6-c1m1.large"); err == nil || !strings.Contains(err.Error(), "无效的阿里云地域标识") {
			t.Fatalf("DescribeInstanceType(%q) expected invalid region error, got %v", bad, err)
		}
		if _, err := svcGoodInit.DescribeInstanceVncURL(context.Background(), bad, "i-1"); err == nil || !strings.Contains(err.Error(), "无效的阿里云地域标识") {
			t.Fatalf("DescribeInstanceVncURL(%q) expected invalid region error, got %v", bad, err)
		}
		if _, _, _, err := svcGoodInit.PrepareNetwork(context.Background(), bad, "192.168.0.0/16", "z-1", ""); err == nil || !strings.Contains(err.Error(), "无效的阿里云地域标识") {
			t.Fatalf("PrepareNetwork(%q) expected invalid region error, got %v", bad, err)
		}
		if bad != "" {
			if _, err := svcGoodInit.InspectEIPProfile(context.Background(), bad, "eip-1"); err == nil || !strings.Contains(err.Error(), "无效的阿里云地域标识") {
				t.Fatalf("InspectEIPProfile(%q) expected invalid region error, got %v", bad, err)
			}
		}
	}

	// 3. Redirect hardening: HTTP 302 from cloud endpoint must never follow redirect.
	var redirected atomic.Bool
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL, http.StatusFound)
	}))
	defer redirectSrv.Close()

	svcRedirect := NewRPCService("ak-test", "sk-test", "cn-hongkong")
	svcRedirect.ECS.Endpoint = redirectSrv.URL
	if _, err := svcRedirect.DescribeRegions(context.Background()); err == nil {
		t.Fatal("expected redirect response to be rejected")
	}
	if redirected.Load() {
		t.Fatal("RPC client followed cross-host HTTP redirect")
	}
}

func TestDescribeInstanceVncURLValidation(t *testing.T) {
	var currentVNC string
	httpClient := &http.Client{Transport: fakeProvider(func(r *http.Request) (*http.Response, error) {
		body := `{"RequestId":"r-vnc","VncUrl":` + `"` + currentVNC + `"}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	s := NewRPCService("ak-test", "sk-test", "cn-hongkong")
	s.ECS.HTTPClient = httpClient

	for _, validVNC := range []string{
		"wss://vncproxy.cn-hongkong.aliyuncs.com/websockify/?s=token123",
		"wss://hk01-vncproxy.aliyun.com/websockify/?s=token456",
	} {
		currentVNC = validVNC
		got, err := s.DescribeInstanceVncURL(context.Background(), "cn-hongkong", "i-test")
		if err != nil || !strings.HasPrefix(got, "https://g.alicdn.com/aliyun/ecs-console-vnc2/0.0.8/index.html?vncUrl=") {
			t.Fatalf("expected valid VNC URL %q to succeed, got %q err=%v", validVNC, got, err)
		}
	}

	for _, badVNC := range []string{
		"",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"http://vncproxy.cn-hongkong.aliyuncs.com/websockify",
		"https://vncproxy.cn-hongkong.aliyuncs.com/websockify",
		"ws://vncproxy.cn-hongkong.aliyuncs.com/websockify",
		"wss://example.invalid/websockify",
		"wss://aliyuncs.com.example.invalid/websockify",
		"wss://evil-aliyuncs.com/websockify",
		"wss://user:secret@vncproxy.cn-hongkong.aliyuncs.com/websockify",
	} {
		currentVNC = badVNC
		if got, err := s.DescribeInstanceVncURL(context.Background(), "cn-hongkong", "i-test"); err == nil {
			t.Fatalf("expected untrusted VncUrl %q to be rejected, got %q", badVNC, got)
		}
	}
}

func TestPrepareNetworkWaitsForPendingVSwitchAndRunInstancesRetriesIncorrectVSwitchStatus(t *testing.T) {
	prevInterval := networkRetryInterval
	networkRetryInterval = 5 * time.Millisecond
	defer func() { networkRetryInterval = prevInterval }()

	var vpcPolls, vswitchPolls, runAttempts atomic.Int32
	var seenClientToken string

	vpcTransport := fakeProvider(func(r *http.Request) (*http.Response, error) {
		action := r.URL.Query().Get("Action")
		switch action {
		case "CreateVpc":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"RequestId":"r-vpc","VpcId":"vpc-new-1"}`))}, nil
		case "DescribeVpcs":
			status := "Pending"
			if vpcPolls.Add(1) >= 2 {
				status = "Available"
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"Vpcs":{"Vpc":[{"VpcId":"vpc-new-1","Status":"` + status + `"}]}}`))}, nil
		case "CreateVSwitch":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"RequestId":"r-vsw","VSwitchId":"vsw-new-1"}`))}, nil
		case "DescribeVSwitches":
			status := "Pending"
			if vswitchPolls.Add(1) >= 3 {
				status = "Available"
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"VSwitches":{"VSwitch":[{"VSwitchId":"vsw-new-1","Status":"` + status + `"}]}}`))}, nil
		default:
			t.Fatalf("unexpected VPC action %q", action)
			return nil, nil
		}
	})

	ecsTransport := fakeProvider(func(r *http.Request) (*http.Response, error) {
		_ = r.ParseForm()
		action := r.URL.Query().Get("Action")
		if action == "" {
			action = r.FormValue("Action")
		}
		switch action {
		case "CreateSecurityGroup":
			if vswitchPolls.Load() < 3 {
				t.Fatalf("CreateSecurityGroup called before VSwitch became Available (polls=%d)", vswitchPolls.Load())
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"RequestId":"r-sg","SecurityGroupId":"sg-new-1"}`))}, nil
		case "AuthorizeSecurityGroup":
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"RequestId":"r-auth"}`))}, nil
		case "RunInstances":
			tok := r.FormValue("ClientToken")
			if tok == "" {
				tok = r.URL.Query().Get("ClientToken")
			}
			if seenClientToken == "" {
				seenClientToken = tok
			} else if seenClientToken != tok {
				t.Fatalf("RunInstances retry changed ClientToken: %q vs %q", seenClientToken, tok)
			}
			if runAttempts.Add(1) < 3 {
				return &http.Response{
					StatusCode: 400,
					Body:       io.NopCloser(strings.NewReader(`{"Code":"IncorrectVSwitchStatus","Message":"The current status of vSwitch does not support this operation."}`)),
				}, nil
			}
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`{"RequestId":"r-run","InstanceIdSets":{"InstanceIdSet":["i-created-ok"]}}`)),
			}, nil
		default:
			t.Fatalf("unexpected ECS action %q", action)
			return nil, nil
		}
	})

	svc := NewRPCService("ak-test", "sk-test", "cn-hongkong")
	svc.VPC.HTTPClient = &http.Client{Transport: vpcTransport}
	svc.ECS.HTTPClient = &http.Client{Transport: ecsTransport}

	vpcID, vswID, sgID, err := svc.PrepareNetworkForPort(context.Background(), "cn-hongkong", "192.168.0.0/16", "cn-hongkong-b", "203.0.113.10/32", 22)
	if err != nil {
		t.Fatalf("PrepareNetworkForPort failed: %v", err)
	}
	if vpcID != "vpc-new-1" || vswID != "vsw-new-1" || sgID != "sg-new-1" {
		t.Fatalf("unexpected network IDs: vpc=%s vsw=%s sg=%s", vpcID, vswID, sgID)
	}
	if vswitchPolls.Load() < 3 {
		t.Fatalf("expected DescribeVSwitches to wait until Available, got %d polls", vswitchPolls.Load())
	}

	res, err := svc.RunInstances(context.Background(), RunRequest{
		RegionID:        "cn-hongkong",
		ZoneID:          "cn-hongkong-b",
		InstanceType:    "ecs.e-c1m1.large",
		ImageID:         "debian_12",
		InstanceName:    "test-node",
		VPCID:           vpcID,
		VSwitchID:       vswID,
		SecurityGroupID: sgID,
		DiskCategory:    "cloud_essd_entry",
		DiskSize:        20,
		PublicIPMode:    "eip",
		Password:        "TestPass123!",
		ClientToken:     "task-token-fixed-1",
	})
	if err != nil || res.InstanceID != "i-created-ok" {
		t.Fatalf("RunInstances should succeed after transient IncorrectVSwitchStatus retries: res=%+v err=%v", res, err)
	}
	if runAttempts.Load() != 3 {
		t.Fatalf("expected 3 RunInstances attempts, got %d", runAttempts.Load())
	}
}
