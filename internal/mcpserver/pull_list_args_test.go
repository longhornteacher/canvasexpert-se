package mcpserver

import (
	"reflect"
	"testing"
)

func TestPullWorkListArguments(t *testing.T) {
	group := int64(3)
	for _, in := range []PullWorkInput{
		{Course: "CS8", List: true},
		{Course: "CS8", Assignment: "Quiz", Session: true, List: true},
		{Course: "CS8", Assignment: "Quiz", GroupID: &group, Session: true, List: true},
	} {
		if args, err := pullWorkArgs(in); err == nil {
			t.Errorf("%+v was accepted as %v", in, args)
		}
	}
	args, err := pullWorkArgs(PullWorkInput{Course: "CS8", Session: true, List: true})
	if err != nil || !reflect.DeepEqual(args, []string{"pull-work", "CS8", "--session", "--list"}) {
		t.Fatalf("list arguments: %v %v", args, err)
	}
}

func TestPullWorkStudentsArguments(t *testing.T) {
	group := int64(3)
	for _, in := range []PullWorkInput{
		{Course: "CS8", Students: []string{"Pikachu"}},
		{Course: "CS8", Assignment: "Quiz", Session: true, Students: []string{"Pikachu"}},
		{Course: "CS8", Assignment: "Quiz", GroupID: &group, Students: []string{"Pikachu"}},
		{Course: "CS8", Assignment: "Quiz", Students: []string{" "}},
	} {
		if args, err := pullWorkArgs(in); err == nil {
			t.Errorf("%+v was accepted as %v", in, args)
		}
	}
	args, err := pullWorkArgs(PullWorkInput{Course: "CS8", Assignment: "Quiz", Students: []string{"Pikachu", "s-12"}})
	if err != nil || !reflect.DeepEqual(args, []string{"pull-work", "CS8", "Quiz", "--student", "Pikachu", "--student", "s-12"}) {
		t.Fatalf("students arguments: %v %v", args, err)
	}
}
