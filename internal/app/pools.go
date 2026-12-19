package app

import "strings"

func Mainland(region string) bool {
	r := strings.ToLower(strings.TrimSpace(region))
	return strings.HasPrefix(r, "cn-") && r != "cn-hongkong"
}
func PoolKey(ak, region string) string {
	if strings.TrimSpace(ak) == "" {
		return ""
	}
	if Mainland(region) {
		return strings.TrimSpace(ak) + "|mainland"
	}
	return strings.TrimSpace(ak) + "|overseas"
}
func (g AccountGroup) PoolID() string {
	if name := strings.TrimSpace(g.PoolAlias); name != "" {
		return PoolKey("shared:"+name, g.RegionID)
	}
	if g.Owner != "" {
		return PoolKey("owner:"+g.Owner, g.RegionID)
	}
	return PoolKey(g.AccessKeyID, g.RegionID)
}
func DefaultLimit(region string) float64 {
	if Mainland(region) {
		return 20
	}
	return 200
}

// NormalizeSiteType unifies legacy "domestic" and "china" values to "china",
// and treats all other values as "international".
func NormalizeSiteType(site string) string {
	switch strings.ToLower(strings.TrimSpace(site)) {
	case "china", "domestic":
		return "china"
	default:
		return "international"
	}
}

// BillingScopeKey builds the shared BSS cache key for an AccessKey + site pair.
func BillingScopeKey(accessKeyID, site string) string {
	ak := strings.TrimSpace(accessKeyID)
	if ak == "" {
		return ""
	}
	return ak + "|" + NormalizeSiteType(site)
}

// AccountBillingIdentity returns the account-level deduplication key for billing/budget pools.
func AccountBillingIdentity(owner, accessKeyID, site string) string {
	normSite := NormalizeSiteType(site)
	if o := strings.TrimSpace(owner); o != "" {
		return "owner:" + o + "|" + normSite
	}
	return BillingScopeKey(accessKeyID, normSite)
}
