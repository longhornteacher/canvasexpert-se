package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"canvasexpertse/internal/domain"
)

func TestScoringLocksFollowTeacherAuthority(t *testing.T) {
	root, syncRoot := makeRulesInstall(t), t.TempDir()
	key := ScoringLockKey{Origin: "https://school.example", CourseID: 7, AssignmentID: 81, UserID: 51}
	lock := ScoringLock{ScoringLockKey: key, Points: domain.MustDecimal("0"), Maximum: domain.MustDecimal("100")}
	if err := SaveScoringLock(root, lock); err != nil {
		t.Fatal(err)
	}
	lock.UserID, lock.Attempt, lock.Points = 52, 2, domain.MustDecimal("7.5")
	if err := SaveScoringLock(root, lock); err != nil {
		t.Fatal(err)
	}
	if _, err := SetRulesLocation(root, syncRoot, nil, ""); err != nil {
		t.Fatal(err)
	}
	other := makeRulesInstall(t)
	if err := writeRulesBinding(other, syncRoot); err != nil {
		t.Fatal(err)
	}
	locks, err := ReadScoringLocks(other)
	if err != nil || !locks.HasAssignment(key.Origin, 7, 81) || !locks.Match("https://SCHOOL.example/", 7, 81, 51, 5) || !locks.Match(key.Origin, 7, 81, 52, 2) {
		t.Fatalf("shared scoring locks = %+v, %v", locks, err)
	}
	if locks.Match(key.Origin, 7, 81, 52, 3) || locks.Match("https://elsewhere.example", 7, 81, 51, 5) || locks.Match(key.Origin, 8, 81, 51, 5) || locks.Match(key.Origin, 7, 82, 51, 5) {
		t.Fatal("a lock crossed identity or attempt boundaries")
	}
	if len(locks.Rows) != 2 || locks.Rows[0].Points.String() != "0" || locks.Rows[1].Points.String() != "7.5" || IsSharedRulePath(scoringLocksFile) {
		t.Fatal("points or privacy lost")
	}
	if err := ReopenScoringLock(other, key); err != nil {
		t.Fatal(err)
	}
	if _, err := SetRulesLocation(root, "", nil, ""); err != nil {
		t.Fatal(err)
	}
	local, err := ReadScoringLocks(root)
	if err != nil || local.Match(key.Origin, 7, 81, 51, 5) || !local.Match(key.Origin, 7, 81, 52, 2) {
		t.Fatalf("return to local lost changes: %+v, %v", local, err)
	}
	if err := writeRulesBinding(other, filepath.Join(syncRoot, "unavailable")); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadScoringLocks(other); err == nil {
		t.Fatal("unavailable authority silently fell back")
	}
}

func TestInvalidScoringLocksCannotBeTreatedAsEmpty(t *testing.T) {
	root := makeRulesInstall(t)
	path, err := ResolveRulesPath(root, scoringLocksFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte(`{"schema":1,"locks":[{"origin":"https://school.example","course_id":7,"assignment_id":81,"user_id":51,"maximum":100}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadScoringLocks(root); err == nil {
		t.Fatal("record with missing points was accepted")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
