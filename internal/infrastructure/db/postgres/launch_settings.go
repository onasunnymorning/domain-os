package postgres

import (
	"fmt"
	"log"
	"time"

	"github.com/onasunnymorning/domain-os/pkg/domain/entities"
	"gorm.io/gorm"
)

// migrateLaunchSettings gives the launch phases from before ADR 0024 the
// default launch settings (open, first come, signed marks accepted), the
// settings a launch phase created today starts with, so that every launch
// phase row validates. GA phases keep the zero value. Idempotent: a launch
// phase with a mode is left alone.
func migrateLaunchSettings(db *gorm.DB) error {
	if !db.Migrator().HasTable("phases") || !db.Migrator().HasColumn("phases", "launch_mode") {
		return nil
	}
	defaults := entities.NewLaunchSettings()
	err := db.Exec(
		"UPDATE phases SET launch_mode = ?, launch_model = ?, launch_accept_signed_marks = ?, launch_accept_code_marks = ?, launch_retain_marks = ? WHERE type = ? AND launch_mode = ''",
		defaults.Mode.String(), defaults.Model.String(), defaults.AcceptSignedMarks, defaults.AcceptCodeMarks, defaults.RetainMarks,
		string(entities.PhaseTypeLaunch),
	).Error
	if err != nil {
		return fmt.Errorf("fill the launch phases' settings: %w", err)
	}
	return nil
}

// retireClaimsModePhases deletes the phases stored with the claims mode,
// which ADR 0026 retired: claims is the TLD's claims window, not a phase.
// Such a phase never held a registration or an application (it answered
// 2306), so nothing refers to it, and one that has started cannot be
// deleted through the API (TLD.DeletePhase keeps current and historic
// phases), so the migration is the only place it can go. Its prices and
// fees go with it (ON DELETE CASCADE). Each is logged with its window, which
// is what the operator needs to set the claims window in the TLD's launch
// plan; nothing is guessed on their behalf. Idempotent: a rerun finds none.
func retireClaimsModePhases(db *gorm.DB) error {
	if !db.Migrator().HasTable("phases") || !db.Migrator().HasColumn("phases", "launch_mode") {
		return nil
	}
	var retired []struct {
		TLDName string `gorm:"column:tld_name"`
		Name    string
		Starts  time.Time
		Ends    *time.Time
	}
	err := db.Raw("DELETE FROM phases WHERE launch_mode = ? RETURNING tld_name, name, starts, ends", entities.LaunchModeClaims).Scan(&retired).Error
	if err != nil {
		return fmt.Errorf("retire the claims-mode phases: %w", err)
	}
	for _, p := range retired {
		ends := "open-ended"
		if p.Ends != nil {
			ends = p.Ends.UTC().Format(time.RFC3339)
		}
		log.Printf("Retired claims-mode phase %s/%s (%s to %s): claims is now the claims window of the TLD's launch plan (ADR 0026)",
			p.TLDName, p.Name, p.Starts.UTC().Format(time.RFC3339), ends)
	}
	return nil
}
