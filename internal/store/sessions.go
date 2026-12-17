package store

import (
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func (s *Store) ListSessions(currentRawCookieID string) ([]app.SessionRecord, error) {
	now := time.Now().Unix()
	rows, err := s.DB.Query(`SELECT id,COALESCE(ip,''),COALESCE(user_agent,''),created_at,expires_at FROM sessions WHERE expires_at>=? ORDER BY created_at DESC`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	trimmedCurrent := strings.TrimSpace(currentRawCookieID)
	currentHash := ""
	if trimmedCurrent != "" {
		currentHash = hashToken(trimmedCurrent)
	}
	items := make([]app.SessionRecord, 0)
	for rows.Next() {
		var rec app.SessionRecord
		if err := rows.Scan(&rec.ID, &rec.IP, &rec.UserAgent, &rec.CreatedAt, &rec.ExpiresAt); err != nil {
			return nil, err
		}
		if len(rec.ID) > 10 {
			rec.IDPrefix = rec.ID[:10] + "..."
		} else {
			rec.IDPrefix = rec.ID
		}
		rec.Current = trimmedCurrent != "" && (rec.ID == currentHash || rec.ID == trimmedCurrent)
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (s *Store) DeleteOtherSessions(currentRawCookieID string) error {
	currentRawCookieID = strings.TrimSpace(currentRawCookieID)
	if currentRawCookieID == "" {
		_, err := s.DB.Exec(`DELETE FROM sessions`)
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE id<>? AND id<>?`, hashToken(currentRawCookieID), currentRawCookieID)
	return err
}
