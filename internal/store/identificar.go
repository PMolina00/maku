package store

import (
	"fmt"
	"time"
)

// MetaQuitado marca un título cuya identificación se quitó a mano: queda sin metadatos y la pasada
// automática no lo vuelve a identificar.
const MetaQuitado = 3

// ReiniciarExtras borra el reparto y los datos de episodios del título para que se vuelvan a pedir.
func (s *Store) ReiniciarExtras(titleID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("reiniciar extras de %d: %w", titleID, err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE title SET meta_reparto='', meta_extra_ok=0, meta_extra_intento=0 WHERE id=?`, titleID); err != nil {
		return fmt.Errorf("reiniciar reparto de %d: %w", titleID, err)
	}
	if _, err := tx.Exec(`UPDATE episode SET ep_meta=0, ep_intento=0, ep_titulo='', ep_desc='', ep_fecha='', ep_minutos=0, ep_still=0
		WHERE season_id IN (SELECT id FROM season WHERE title_id=?)`, titleID); err != nil {
		return fmt.Errorf("reiniciar episodios de %d: %w", titleID, err)
	}
	return tx.Commit()
}

// QuitarMeta deja el título sin metadatos y lo marca MetaQuitado para que no se reidentifique solo.
func (s *Store) QuitarMeta(titleID int64, ahora time.Time) error {
	if err := s.ReiniciarExtras(titleID); err != nil {
		return err
	}
	_, err := s.db.Exec(`UPDATE title SET meta_estado=?, meta_intento=?, meta_imgs=0, tmdb_id=NULL, meta_titulo='', meta_original='',
		overview=NULL, meta_generos='', meta_nota=0, meta_anio=0, meta_minutos=0, meta_poster='', meta_fondo='', meta_color='' WHERE id=?`,
		MetaQuitado, ahora.Unix(), titleID)
	if err != nil {
		return fmt.Errorf("quitar metadatos de %d: %w", titleID, err)
	}
	return nil
}
