package actions

import (
	"context"
	"net"
	"slices"
	"time"

	"go.laravel.com/model"

	"app/models"
)

type DNSCheck struct {
	Addresses []string `json:"addresses"`
	Expected  []string `json:"expected"`
	OK        bool     `json:"ok"`
	Error     string   `json:"error,omitempty"`
}

// CheckDNS looks up the domain and compares it with the address of the server its service runs on.
func CheckDNS(ctx context.Context, domain *models.Domain, svc *models.Service) (DNSCheck, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var check DNSCheck
	expected, err := serverAddresses(ctx, svc)
	if err != nil {
		return check, err
	}
	check.Expected = expected

	addresses, err := net.DefaultResolver.LookupHost(ctx, domain.Host)
	if err != nil {
		check.Error = "The domain doesn't resolve yet."
		return check, nil
	}
	check.Addresses = addresses
	check.OK = len(expected) > 0 && slices.ContainsFunc(addresses, func(a string) bool { return slices.Contains(expected, a) })

	return check, nil
}

// ServerIP is the first public address of the service's server, or "" when it isn't known.
func ServerIP(ctx context.Context, svc *models.Service) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	addresses, err := serverAddresses(ctx, svc)
	if err != nil || len(addresses) == 0 {
		return ""
	}

	return addresses[0]
}

func serverAddresses(ctx context.Context, svc *models.Service) ([]string, error) {
	if svc.ServerID == nil {
		ip, err := LocalIP(ctx)
		if err != nil || ip == "" {
			return nil, err
		}
		return []string{ip}, nil
	}

	server, err := model.Find[models.Server](ctx, *svc.ServerID)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(server.Host) != nil {
		return []string{server.Host}, nil
	}
	addresses, err := net.DefaultResolver.LookupHost(ctx, server.Host)
	if err != nil {
		return nil, nil
	}

	return addresses, nil
}
