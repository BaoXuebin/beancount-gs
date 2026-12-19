package db

import "context"

// Read one consistent snapshot for a single turn, including built-in overrides.
func (s *Store) SkillSettings(ctx context.Context, ledger string) (map[string]string, map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,document,NULL FROM skill_packages
 UNION ALL SELECT skill,NULL,enabled FROM ledger_skills WHERE ledger_id=?`, ledger)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	packages := map[string]string{}
	flags := map[string]bool{}
	for rows.Next() {
		var id string
		var doc *string
		var enabled *bool
		if err := rows.Scan(&id, &doc, &enabled); err != nil {
			return nil, nil, err
		}
		if doc != nil {
			packages[id] = *doc
		} else {
			flags[id] = *enabled
		}
	}
	return packages, flags, rows.Err()
}

func (s *Store) InstallSkill(ctx context.Context, id, document string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO skill_packages SELECT ?,? WHERE (SELECT count(*) FROM skill_packages)<64`, id, document)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *Store) EnableSkill(ctx context.Context, ledger, id string, enabled, installed bool) (bool, error) {
	key := id
	if installed {
		key = "zip:" + id
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO ledger_skills(ledger_id,skill,enabled)
 SELECT ?,?,? WHERE ?=0 OR EXISTS(SELECT 1 FROM skill_packages WHERE id=?)
 ON CONFLICT(ledger_id,skill) DO UPDATE SET enabled=excluded.enabled`, ledger, key, enabled, installed, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *Store) UninstallSkill(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM ledger_skills WHERE skill=? AND EXISTS(SELECT 1 FROM skill_packages WHERE id=?)", "zip:"+id, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM skill_packages WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}
