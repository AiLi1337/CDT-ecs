package notify

import (
	"context"
	"strings"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestConfigFromSettingsAcceptsLegacyBooleanValues(t *testing.T) {
	config := ConfigFromSettings(map[string]string{
		"notify_email_enabled": "false",
		"notify_tg_enabled":    "true",
		"notify_wh_enabled":    "false",
	}, nil)
	if config.EmailEnabled || !config.TelegramEnabled || config.WebhookEnabled {
		t.Fatalf("legacy notification switches were not interpreted: %#v", config)
	}
}

func TestDispatcherFailsClosedOnUnknownTelegramProxyAndMetadataWebhook(t *testing.T) {
	app.SetAllowLoopbackForTest(false)
	d := Dispatcher{
		Config: EventConfig{
			TelegramEnabled: true,
			TelegramToken:   "123456789:AAH_dispatcher_secret_token",
			TelegramChatID:  "42",
			TelegramProxy:   "unknown_proxy",
			WebhookEnabled:  true,
			WebhookURL:      "http://100.100.100.200/hook/secret-key-abc",
		},
	}
	err := d.Dispatch(context.Background(), Event{Title: "告警", Text: "测试"})
	if err == nil {
		t.Fatal("expected dispatcher to fail on unknown proxy and metadata SSRF")
	}
	if strings.Contains(err.Error(), "AAH_dispatcher_secret_token") || strings.Contains(err.Error(), "secret-key-abc") {
		t.Fatalf("dispatcher leaked secret in error: %s", err.Error())
	}
}
