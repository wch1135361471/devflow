package main

import (
	"strings"
	"testing"
)

func TestFollowChecks(t *testing.T) {
	p := pull{State: "OPEN", HeadRefOid: "candidate", BaseRefOid: "base", HeadRefName: "task", BaseRefName: "main"}
	task := Task{Config: Config{Target: "main"}, Branch: "task", Base: "base"}
	if p.verify(task, "candidate") != nil || p.verify(task, "changed") == nil {
		t.Fatal("incorrect PR head validation")
	}
	p.BaseRefOid = "elsewhere"
	if p.verify(task, "candidate") == nil {
		t.Fatal("accepted moved target")
	}
	p.StatusCheckRollup = []checkRun{{State: "PENDING"}, {State: "SUCCESS"}, {Status: "COMPLETED", Conclusion: "FAILURE"}}
	failed, pending := p.checks()
	if len(failed) != 1 || !pending {
		t.Fatal(failed, pending)
	}
}

func TestFeedbackScope(t *testing.T) {
	c := comment{ID: "1", AuthorAssociation: "MEMBER", Body: "fix this"}
	var d discussion
	d.Comments.Nodes = []comment{{ID: "2", AuthorAssociation: "NONE", Body: "ignore me"}}
	d.ReviewThreads.Nodes = []thread{{IsResolved: true, Comments: comments{Nodes: []comment{c}}}}
	keys, _, open, err := d.collect(nil)
	if err != nil || open || len(keys) != 0 {
		t.Fatal(keys, err)
	}
	d.ReviewThreads.Nodes[0].IsResolved = false
	keys, _, open, err = d.collect(nil)
	if err != nil || !open || len(keys) != 1 {
		t.Fatal(keys, err)
	}
	seen := map[string]bool{keys[0]: true}
	keys, _, _, _ = d.collect(seen)
	if len(keys) != 0 {
		t.Fatal("duplicate")
	}
	d.ReviewThreads.Nodes[0].Comments.Nodes[0].Body = "new finding"
	keys, _, _, _ = d.collect(seen)
	if len(keys) != 1 {
		t.Fatal("missed edit")
	}
}

func TestLessons(t *testing.T) {
	if lesson(`{"lesson":"guard empty rows"}`) != "guard empty rows" {
		t.Fatal("missing note")
	}
	if lesson("PASS\nDEVFLOW_LESSON=password: example") != "" {
		t.Fatal("sensitive note")
	}
	if strings.Contains(excerpt("Authorization: Bearer example\nerror", 200), "example") {
		t.Fatal("unsafe log")
	}
}
