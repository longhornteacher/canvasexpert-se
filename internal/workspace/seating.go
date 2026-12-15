package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Seating charts are private teacher data like contacts: the WebUI alone edits
// them, they follow UserSync, and they are never ordinary agent context.
const seatingFile = ".cse/seating.json"

// Room coordinates are in a fixed 1000 x 640 floor plan.
const (
	SeatingRoomWidth  = 1000
	SeatingRoomHeight = 640
	seatingMaxItems   = 80
	seatingMaxRules   = 200
)

// SeatingSeats is how many students each kind of furniture seats. Desk and
// door are landmarks with no seats.
var SeatingSeats = map[string]int{"quad": 4, "tri": 3, "pair": 2, "single": 1, "six": 6, "row4": 4, "desk": 0, "door": 0}

var (
	seatingID      = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
	seatingSeatKey = regexp.MustCompile(`^([a-z0-9]{1,16}):([0-9])$`)
)

type SeatingItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	Rot  bool   `json:"rot,omitempty"`
}

// SeatingRoom is the furniture of one physical room, shared by every class
// taught there.
type SeatingRoom struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Items []SeatingItem `json:"items"`
}

// SeatingRule is a private placement rule. A and B are student keys
// (ContactKey); B is empty for "front".
type SeatingRule struct {
	Type string `json:"type"`
	A    string `json:"a"`
	B    string `json:"b,omitempty"`
	Why  string `json:"why,omitempty"`
}

// SeatingClass is one course's chart: which room, who sits where (seat key
// "itemID:index" to student key), who stays put on shuffle, and the rules.
type SeatingClass struct {
	Room   string            `json:"room"`
	Seats  map[string]string `json:"seats"`
	Locked []string          `json:"locked,omitempty"`
	Rules  []SeatingRule     `json:"rules,omitempty"`
}

type SeatingStore struct {
	Schema  int                     `json:"schema"`
	Rooms   []SeatingRoom           `json:"rooms"`
	Classes map[string]SeatingClass `json:"classes"`
	// Version identifies the saved file so a long-open page can tell it changed.
	Version string `json:"-"`
	path    string
}

// SeatingClassKey names a course across PCs: Canvas origin and course ID.
func SeatingClassKey(instance string, courseID int64) string {
	return fmt.Sprintf("%s/%d", strings.ToLower(strings.TrimRight(instance, "/")), courseID)
}

func OpenSeating(root string) (*SeatingStore, error) {
	p, err := ResolveRulesPath(root, seatingFile)
	if err != nil {
		return nil, err
	}
	s := &SeatingStore{Schema: 1, Classes: map[string]SeatingClass{}, path: p}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("could not read the private seating charts")
	}
	if s.Schema != 1 {
		return nil, fmt.Errorf("unsupported private seating charts file")
	}
	if s.Classes == nil {
		s.Classes = map[string]SeatingClass{}
	}
	s.Version = studentsVersion(b)
	return s, nil
}

func (s *SeatingStore) Save() error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFile(s.path, b, 0600); err != nil {
		return err
	}
	s.Version = studentsVersion(b)
	return nil
}

func (s *SeatingStore) Room(id string) (SeatingRoom, bool) {
	for _, r := range s.Rooms {
		if r.ID == id {
			return r, true
		}
	}
	return SeatingRoom{}, false
}

// VersionFor identifies what one class's page depends on: its own chart and
// the shared rooms. Other classes' charts do not change it, so saving one class
// never blocks another class open in a second tab.
func (s *SeatingStore) VersionFor(key string) string {
	b, _ := json.Marshal(struct {
		Chart SeatingClass
		Rooms []SeatingRoom
	}{s.Classes[key], s.Rooms})
	return studentsVersion(b)
}

// UsedBy returns the class keys whose chart uses the room.
func (s *SeatingStore) UsedBy(roomID string) []string {
	var out []string
	for k, c := range s.Classes {
		if c.Room == roomID {
			out = append(out, k)
		}
	}
	return out
}

// ValidateRoom checks a room the WebUI sent before it is saved.
func ValidateRoom(r SeatingRoom) error {
	if !seatingID.MatchString(r.ID) {
		return fmt.Errorf("room id is invalid")
	}
	name := strings.TrimSpace(r.Name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return fmt.Errorf("give the room a name of up to 40 characters")
	}
	if len(r.Items) > seatingMaxItems {
		return fmt.Errorf("a room can hold at most %d pieces of furniture", seatingMaxItems)
	}
	seen := map[string]bool{}
	for _, it := range r.Items {
		if !seatingID.MatchString(it.ID) || seen[it.ID] {
			return fmt.Errorf("furniture id is invalid or repeated")
		}
		seen[it.ID] = true
		if _, ok := SeatingSeats[it.Type]; !ok {
			return fmt.Errorf("unknown furniture %q", it.Type)
		}
		if it.X < 0 || it.Y < 0 || it.X > SeatingRoomWidth || it.Y > SeatingRoomHeight {
			return fmt.Errorf("furniture is outside the room")
		}
	}
	return nil
}

// ValidateClass checks a class chart against its room and the students the
// teacher may seat (keys from the course roster).
func ValidateClass(c SeatingClass, room SeatingRoom, students map[string]bool) error {
	if c.Room != room.ID {
		return fmt.Errorf("chart names a different room")
	}
	seatsIn := map[string]int{}
	for _, it := range room.Items {
		seatsIn[it.ID] = SeatingSeats[it.Type]
	}
	placed := map[string]bool{}
	for seat, who := range c.Seats {
		m := seatingSeatKey.FindStringSubmatch(seat)
		if m == nil {
			return fmt.Errorf("seat %q is invalid", seat)
		}
		if n, ok := seatsIn[m[1]]; !ok || int(m[2][0]-'0') >= n {
			return fmt.Errorf("seat %q is not in this room", seat)
		}
		if !students[who] {
			return fmt.Errorf("a seated student is not in this class")
		}
		if placed[who] {
			return fmt.Errorf("a student has two seats")
		}
		placed[who] = true
	}
	for _, who := range c.Locked {
		if !students[who] {
			return fmt.Errorf("a kept student is not in this class")
		}
	}
	if len(c.Rules) > seatingMaxRules {
		return fmt.Errorf("too many seating rules")
	}
	for _, r := range c.Rules {
		if !students[r.A] {
			return fmt.Errorf("a seating rule names a student not in this class")
		}
		switch r.Type {
		case "front":
			if r.B != "" {
				return fmt.Errorf("a near-the-front rule names one student")
			}
		case "apart", "together":
			if !students[r.B] || r.B == r.A {
				return fmt.Errorf("a seating rule needs two different students in this class")
			}
		default:
			return fmt.Errorf("unknown seating rule %q", r.Type)
		}
		if utf8.RuneCountInString(r.Why) > 80 {
			return fmt.Errorf("keep a rule's reason under 80 characters")
		}
	}
	return nil
}

// PutRoom replaces or adds a room. Seats on furniture the room no longer has
// are dropped from every class that uses it, so those students show as not
// seated next time.
func (s *SeatingStore) PutRoom(r SeatingRoom) {
	r.Name = strings.TrimSpace(r.Name)
	replaced := false
	for i := range s.Rooms {
		if s.Rooms[i].ID == r.ID {
			s.Rooms[i] = r
			replaced = true
		}
	}
	if !replaced {
		s.Rooms = append(s.Rooms, r)
	}
	seatsIn := map[string]int{}
	for _, it := range r.Items {
		seatsIn[it.ID] = SeatingSeats[it.Type]
	}
	for k, c := range s.Classes {
		if c.Room != r.ID {
			continue
		}
		for seat := range c.Seats {
			m := seatingSeatKey.FindStringSubmatch(seat)
			if m == nil || int(m[2][0]-'0') >= seatsIn[m[1]] {
				delete(c.Seats, seat)
			}
		}
		s.Classes[k] = c
	}
}
