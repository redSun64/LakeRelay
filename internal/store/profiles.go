package store

import (
	"context"
	"github.com/redSun64/LakeRelay/internal/model"
)

// SaveProfile links existing databases in place and creates new ones atomically.
// Only the profile owns credentials. Each member keeps its ID, policy and pool.
func (s *Store) SaveProfile(ctx context.Context, base model.Connection, members []model.Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := base.ProfileID
	if id == "" {
		id = NewID("profile")
		_, err = tx.ExecContext(ctx, `INSERT INTO connection_profiles(id,workspace_id,name,kind,host,port,username,encrypted_password,secret_ref,ssl_mode) VALUES(?,?,?,?,?,?,?,?,?,?)`, id, base.WorkspaceID, base.ProfileName, base.Kind, base.Host, base.Port, base.Username, base.EncryptedPassword, base.SecretRef, base.SSLMode)
	} else {
		var existingKind string
		if err = tx.QueryRowContext(ctx, "SELECT kind FROM connection_profiles WHERE workspace_id=? AND id=?", base.WorkspaceID, id).Scan(&existingKind); err != nil {
			return ErrConflict
		}
		if existingKind != base.Kind {
			return ErrConflict
		}
		var count int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM connections WHERE workspace_id=? AND profile_id=?", base.WorkspaceID, id).Scan(&count); err != nil {
			return err
		}
		for _, m := range members {
			if m.ProfileID == id {
				count--
			}
		}
		if count != 0 {
			return ErrConflict
		}
		_, err = tx.ExecContext(ctx, `UPDATE connection_profiles SET name=?,host=?,port=?,username=?,encrypted_password=?,secret_ref=?,ssl_mode=? WHERE workspace_id=? AND id=? AND kind=?`, base.ProfileName, base.Host, base.Port, base.Username, base.EncryptedPassword, base.SecretRef, base.SSLMode, base.WorkspaceID, id, base.Kind)
	}
	if err != nil {
		return err
	}
	for _, m := range members {
		if m.WorkspaceID != base.WorkspaceID || m.Kind != base.Kind || !model.FamilySupportsDirect(model.FamilyOfKind(m.Kind)) || m.Purpose != "direct" || (m.ProfileID != "" && m.ProfileID != id) {
			return ErrConflict
		}
		if m.ID == "" {
			m.EncryptedPassword, m.SecretRef = "", ""
			m, err = createConnection(ctx, tx, m)
			if err != nil {
				return err
			}
		}
		result, e := tx.ExecContext(ctx, `UPDATE connections SET profile_id=?,host=?,port=?,username=?,ssl_mode=?,encrypted_password='',secret_ref='',revision=revision+1,updated_at=? WHERE workspace_id=? AND id=? AND revision=? AND profile_id=?`, id, base.Host, base.Port, base.Username, base.SSLMode, model.NowISO(), base.WorkspaceID, m.ID, m.Revision, m.ProfileID)
		if e != nil {
			return e
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return ErrConflict
		}
	}
	return tx.Commit()
}
