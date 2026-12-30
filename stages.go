package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// A workflow is linear. Approval, retries and publication remain runner-owned.
type Stage struct {
	ID      string
	Role    string
	Harness string
	Prompt  string
	Skills  []string
	Accept  []Command
	Command Command
}

type Workflow struct {
	Name      string
	Paths     []string
	Target    string
	Publish   bool
	Harnesses map[string]Command
	Stages    []Stage
}

func decodeWorkflow(raw []byte) (Config, error) {
	var w Workflow
	d := yaml.NewDecoder(bytes.NewReader(raw))
	d.KnownFields(true)
	if err := d.Decode(&w); err != nil {
		return Config{}, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return Config{}, errors.New("expected a single YAML document")
	}
	c := Config{Paths: w.Paths, Target: w.Target, Publish: w.Publish, Name: w.Name,
		Harnesses: w.Harnesses, Stages: w.Stages}
	if len(c.Stages) == 0 {
		return c, errors.New("missing stages")
	}
	if c.Target == "" && !c.Publish {
		c.Target = "HEAD"
	}
	return c, nil
}

func validCommand(cmd Command) bool { return len(cmd) > 0 && strings.TrimSpace(cmd[0]) != "" }

func (c Config) validateStages() error {
	ids := map[string]bool{}
	planned, developed, reviewed, checked := false, false, false, false
	for name, cmd := range c.Harnesses {
		if !identifier.MatchString(name) || !validCommand(cmd) {
			return fmt.Errorf("invalid harness %q", name)
		}
	}
	for _, s := range c.Stages {
		if !identifier.MatchString(s.ID) || ids[s.ID] {
			return fmt.Errorf("invalid or duplicate stage %q", s.ID)
		}
		ids[s.ID] = true
		if len(s.Command) > 0 {
			agentOptions := s.Role != "" || s.Harness != "" || len(s.Skills) > 0 || s.Prompt != ""
			if agentOptions || !validCommand(s.Command) {
				return fmt.Errorf("%s: command stages cannot use agent options", s.ID)
			}
		} else if !validCommand(c.Harnesses[s.Harness]) {
			return fmt.Errorf("%s: unknown harness %q", s.ID, s.Harness)
		}
		for _, cmd := range s.Accept {
			if !validCommand(cmd) {
				return fmt.Errorf("%s: invalid acceptance command", s.ID)
			}
		}
		switch s.Role {
		case "plan":
			if developed {
				return fmt.Errorf("%s: planning must precede development", s.ID)
			}
			planned = true
		case "develop":
			if !planned || reviewed {
				return fmt.Errorf("%s: expected development after planning and before review", s.ID)
			}
			developed = true
			checked = false
		case "review":
			if !developed {
				return fmt.Errorf("%s: review requires development", s.ID)
			}
			reviewed = true
		case "":
			if !developed || !validCommand(s.Command) {
				return fmt.Errorf("%s: expected post-development command", s.ID)
			}
			checked = true
		default:
			return fmt.Errorf("%s: invalid role %q", s.ID, s.Role)
		}
		if developed && len(s.Accept) > 0 {
			checked = true
		}
	}
	if !reviewed || !checked {
		return errors.New("require plan, develop, review and a check after the last development")
	}
	return nil
}

func (c Config) pipeline() []Stage {
	if len(c.Stages) > 0 {
		return c.Stages
	}
	return []Stage{
		{ID: "plan", Role: "plan", Command: c.Plan},
		{ID: "develop", Role: "develop", Command: c.Develop},
		{ID: "check", Command: c.Check},
		{ID: "review", Role: "review", Command: c.Review},
	}
}

func (t Task) invoke(tree string, s Stage, prompt string) (string, error) {
	event(tree, "stage", s.ID)
	fmt.Println("Stage", s.ID, s.Harness)
	cmd := s.Command
	if s.Harness != "" {
		cmd = t.Harnesses[s.Harness]
	}
	if s.Role == "" {
		return run(tree, cmd, "")
	}
	var b strings.Builder
	for _, name := range s.Skills {
		ref, ok := t.Bindings[name]
		if !ok {
			return "", fmt.Errorf("unbound skill %q", name)
		}
		data, err := ref.read()
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\nSkill %s (%s):\n%s\n", name, ref.Path, data)
	}
	if b.Len() > 0 {
		b.WriteString("Apply relevant guidance within this non-interactive stage. Respect approval and output rules.\n")
	}
	if s.Prompt != "" {
		b.WriteString(s.Prompt + "\n")
	}
	b.WriteString(prompt)
	return ask(tree, cmd, b.String())
}

func (s Stage) accept(tree, out string) (string, error) {
	var evidence strings.Builder
	for i, cmd := range s.Accept {
		fmt.Println("Acceptance", s.ID, i+1, cmd[0])
		result, err := run(tree, cmd, out)
		if err != nil {
			return "", fmt.Errorf("%s acceptance %d: %w", s.ID, i+1, err)
		}
		fmt.Fprintf(&evidence, "\n%s acceptance %d passed: %s", s.ID, i+1, result)
	}
	event(tree, "pass", s.ID)
	return evidence.String(), nil
}

func (t Task) design(tree, prompt string) (string, error) {
	var plans strings.Builder
	for _, s := range t.pipeline() {
		if s.Role != "plan" {
			break
		}
		out, err := t.invoke(tree, s, prompt+"\nEarlier planning output:\n"+plans.String())
		if err != nil {
			return "", fmt.Errorf("%s: %w", s.ID, err)
		}
		evidence, err := s.accept(tree, out)
		if err != nil {
			return "", err
		}
		if err = t.verifyOrigin(tree); err != nil {
			return "", err
		}
		if err = clean(tree, t.Base); err != nil {
			return "", err
		}
		if len(t.Stages) == 0 || (t.Automatic && !t.Report) {
			return out, nil
		}
		fmt.Fprintf(&plans, "## %s\n%s%s\n", s.ID, out, evidence)
	}
	return plans.String(), nil
}
