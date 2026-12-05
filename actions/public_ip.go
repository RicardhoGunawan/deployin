package actions

import (
	"cmp"
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"

	"app/models"
)

// ipLookups answer with the caller's address as plain text; the second is only asked when the first fails.
var ipLookups = []string{"https://api.ipify.org", "https://ifconfig.me/ip"}

const ipRefresh = 6 * time.Hour

// LocalIP is the public address of the server the panel runs on: the one typed under Web Server, else the detected one.
func LocalIP(ctx context.Context) (string, error) {
	manual, err := models.Setting(ctx, models.SettingPublicIP)
	if err != nil {
		return "", err
	}
	detected, err := models.Setting(ctx, models.SettingDetectedIP)

	return cmp.Or(manual, detected), err
}

// DetectPublicIP finds the address this server reaches the internet from, so services on it get domains without anyone
// typing the IP. It runs every minute but only asks again once the stored answer is older than ipRefresh.
func DetectPublicIP(ctx context.Context) error {
	checked, err := db.Table("settings").WhereEq("key", models.SettingDetectedIP).Value[time.Time](ctx, "updated_at")
	if _, missing := errors.AsType[*db.NotFoundError](err); !missing {
		if err != nil {
			return err
		}
		if date.Now(ctx).Sub(checked) < ipRefresh {
			return nil
		}
	}

	for _, url := range ipLookups {
		res, err := httpclient.Timeout(5*time.Second).Get(ctx, url)
		if err != nil || !res.Successful() {
			continue
		}
		ip, err := netip.ParseAddr(strings.TrimSpace(res.Text()))
		if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			continue
		}

		return models.SetSetting(ctx, models.SettingDetectedIP, ip.String())
	}

	return errors.New("couldn't detect this server's public IP")
}
