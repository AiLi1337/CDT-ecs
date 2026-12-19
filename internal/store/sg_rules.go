package store

import (
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func (s *Store) AddSGTempRule(r app.SGTempRule) (int64, error) {
	now := time.Now().Unix()
	if r.CreatedAt == 0 {
		r.CreatedAt = now
	}
	res, err := s.DB.Exec(`INSERT INTO sg_temp_rules(account_id,region_id,security_group_id,rule_id,direction,ip_protocol,port_range,cidr,ddns_domain,description,expires_at,last_synced_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.AccountID, r.RegionID, r.SecurityGroupID, r.RuleID, r.Direction, r.IPProtocol, r.PortRange, r.CIDR, r.DDNSDomain, r.Description, r.ExpiresAt, r.LastSyncedAt, r.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListSGTempRules(accountID int64) ([]app.SGTempRule, error) {
	query := `SELECT id,account_id,region_id,security_group_id,COALESCE(rule_id,''),COALESCE(direction,'ingress'),COALESCE(ip_protocol,'tcp'),port_range,cidr,COALESCE(ddns_domain,''),COALESCE(description,''),COALESCE(expires_at,0),COALESCE(last_synced_at,0),created_at FROM sg_temp_rules`
	var args []any
	if accountID > 0 {
		query += ` WHERE account_id=?`
		args = append(args, accountID)
	}
	query += ` ORDER BY id DESC`
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.SGTempRule, 0)
	for rows.Next() {
		var r app.SGTempRule
		if err := rows.Scan(&r.ID, &r.AccountID, &r.RegionID, &r.SecurityGroupID, &r.RuleID, &r.Direction, &r.IPProtocol, &r.PortRange, &r.CIDR, &r.DDNSDomain, &r.Description, &r.ExpiresAt, &r.LastSyncedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateSGTempRuleSync(id int64, ruleID, cidr string, syncedAt int64) error {
	_, err := s.DB.Exec(`UPDATE sg_temp_rules SET rule_id=?,cidr=?,last_synced_at=? WHERE id=?`, ruleID, cidr, syncedAt, id)
	return err
}

func (s *Store) DeleteSGTempRule(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM sg_temp_rules WHERE id=?`, id)
	return err
}

func (s *Store) DeleteSGTempRulesByRuleID(sgID, ruleID string) error {
	_, err := s.DB.Exec(`DELETE FROM sg_temp_rules WHERE security_group_id=? AND rule_id=?`, sgID, ruleID)
	return err
}
