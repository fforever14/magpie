package provider

import (
	"errors"
	"fmt"
	"github.com/yetone/magpie/internal/settings"
	"slices"
	"strings"
)

// A model's specs — its context window, its reply limit, whether it takes
// images and which reasoning levels it has — come from the vendor's own
// list, else models.dev. A custom provider's model neither lists has none
// of them known, and the GUI shows it with no badges, the gateway routes
// it with no window and agents are told nothing of it (Dani Ariyanto on
// Discord: kenari/*:free, experiential-labs/deepseek-v4.1-flash-uncensored).
// `magpie model spec` says them all at once, over every one of those
// sources. Each part is kept where the setting of its own already keeps
// it, so there is one value per part, which every reader already goes by
// (entryFor and the helpers it uses): the window in the provider's own
// Contexts (SetContext, a routing input), the reply limit in settings'
// ModelOutputs, vision in ModelImages and the levels in ModelEfforts and
// ModelReasonless. None of them is touched by a catalog sync.

// SpecChange is what `magpie model spec` changes of one model. Each part
// left nil stays as it is.
type SpecChange struct {
	// Context and Output are numbers of tokens; 0 takes the user's away.
	Context, Output *int
	// Vision is "on", "off", or "auto" for the vendor's list's answer.
	Vision *string
	// Reasoning is the levels the model offers: a range ("low-high"), a
	// list ("low,medium,high"), "off" for no reasoning ask at all, or
	// "auto" for the levels its list gives.
	Reasoning, ReasoningOverride *string
}

// Auto is the word that takes one part of a spec back to the vendor's list
// and models.dev.
const Auto = "auto"

// ParseLevels is a typed reasoning answer for p's model: the levels to keep
// in their order, and off for no reasoning ask. "auto" is no levels and not
// off. Levels are the model's own when its list gives them, else any of
// Levels, and Persistent where p can say it (HandLevels); a range runs from
// one to the other in that order, both included.
func (p *Provider) ParseLevels(model, v string) (levels []string, off bool, err error) {
	return p.parseLevels(p.Known(model), model, v)
}

func (p Provider) parseLevels(known []string, model, v string) (levels []string, off bool, err error) {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "off", "no", "false":
		return nil, true, nil
	case Auto, "default", "reset":
		return nil, false, nil
	case "":
		return nil, false, errors.New("reasoning is a range of levels (low-high), a list (low,medium,high), off or auto")
	}
	order := known
	if len(order) == 0 {
		order = p.HandLevels(model)
	}
	notLevel := func(l string) error {
		if len(known) > 0 {
			return fmt.Errorf("%s/%s has no reasoning level %q (it has %s)", p.ID, model, l, strings.Join(order, ", "))
		}
		return p.notHandLevel(model, l)
	}
	for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '/' }) {
		from, to, isRange := strings.Cut(strings.ReplaceAll(part, "–", "-"), "-")
		a := slices.Index(order, from)
		if a < 0 {
			return nil, false, notLevel(from)
		}
		b := a
		if isRange {
			if b = slices.Index(order, to); b < 0 {
				return nil, false, notLevel(to)
			}
			if b < a {
				return nil, false, fmt.Errorf("the range %s runs backwards: levels go %s", part, strings.Join(order, ", "))
			}
		}
		for _, l := range order[a : b+1] {
			if !slices.Contains(levels, l) {
				levels = append(levels, l)
			}
		}
	}
	if len(levels) == 0 {
		return nil, false, errors.New("reasoning is a range of levels (low-high), a list (low,medium,high), off or auto")
	}
	return levels, false, nil
}

// setModelEffortOverride gives a provider's model, spelt "provider/model",
// the reasoning levels it takes in place of its vendor's list's (#8107),
// each one of Levels, or Persistent where p can say it (HandLevels); none
// takes the override away.
func setModelEffortOverride(ref string, levels []string) (bool, error) {
	p, model, err := splitRef(ref)
	if err != nil {
		return false, err
	}
	key := p.ID + "/" + model
	for i, l := range levels {
		levels[i] = strings.ToLower(strings.TrimSpace(l))
		if !slices.Contains(p.HandLevels(model), levels[i]) {
			return false, p.notHandLevel(model, l)
		}
	}
	if len(levels) > 0 && !p.serves(model) {
		return false, fmt.Errorf("%s has no model %s (magpie provider %s lists them)", p.ID, model, p.ID)
	}
	return setEffortOverride(key, effortsKept(nil, levels))
}

// setEffortOverride writes the levels key takes in place of its vendor's
// (ModelEffortOverrides), none for the vendor's; levels given take back a
// word that it takes no reasoning ask.
func setEffortOverride(key string, levels []string) (bool, error) {
	s := settings.Load()
	if slices.Equal(s.ModelEffortOverrides[key], levels) && (len(levels) == 0 || !s.ModelReasonless[key]) {
		return false, nil
	}
	if len(levels) == 0 {
		delete(s.ModelEffortOverrides, key)
	} else {
		if s.ModelEffortOverrides == nil {
			s.ModelEffortOverrides = map[string][]string{}
		}
		s.ModelEffortOverrides[key] = levels
		delete(s.ModelReasonless, key)
	}
	return true, settings.Save(s)
}

func hasModelSpecKey(s settings.Settings, key string) bool {
	if _, ok := s.ModelOutputs[key]; ok {
		return true
	}
	if _, ok := s.ModelImages[key]; ok {
		return true
	}
	if _, ok := s.ModelEfforts[key]; ok {
		return true
	}
	return s.ModelReasonless[key] || len(s.ModelEffortOverrides[key]) > 0
}

// goneSpecKey is ref's settings key as typed, when its provider id is no
// provider's id now and a spec of the user's is kept under that key: the
// spec of a provider that has gone, which outlives it. Whatever takes a
// part of a spec away takes it from there, and never from a live provider
// that id is the display name of (#8803). "" otherwise.
func goneSpecKey(ref string) string {
	pid, model, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(ref), "magpie/"), "/")
	if !ok || pid == "" || model == "" || model == "*" || IsGroupRef(pid+"/"+model) {
		return ""
	}
	if p, err := Find(pid); err == nil && p.ID == pid {
		return ""
	}
	key := pid + "/" + model
	if !hasModelSpecKey(settings.Load(), key) {
		return ""
	}
	return key
}

// dropGoneSpec takes the parts c gives auto off the spec kept under key
// for a provider that has gone (goneSpecKey). Its window was the
// provider's own and went with it. It reports whether anything changed.
func dropGoneSpec(key string, c SpecChange) (bool, error) {
	s := settings.Load()
	changed := false
	if _, ok := s.ModelOutputs[key]; ok && c.Output != nil {
		delete(s.ModelOutputs, key)
		changed = true
	}
	if _, ok := s.ModelImages[key]; ok && c.Vision != nil {
		delete(s.ModelImages, key)
		changed = true
	}
	if _, ok := s.ModelEfforts[key]; (ok || s.ModelReasonless[key]) && c.Reasoning != nil {
		delete(s.ModelEfforts, key)
		delete(s.ModelReasonless, key)
		changed = true
	}
	if len(s.ModelEffortOverrides[key]) > 0 && c.ReasoningOverride != nil {
		delete(s.ModelEffortOverrides, key)
		changed = true
	}
	if !changed {
		return false, nil
	}
	return true, settings.Save(s)
}

// SpecPart is one part of a model's spec as it is in force: its value and
// where it came from — "model" for what the user set on it, "provider" for
// what they set on every model of its provider, "" for the vendor's list
// and models.dev.
type SpecPart struct {
	Value string
	From  string
}

// Spec is a model's spec as magpie goes by it: the entry the gateway routes
// and the GUI and agents are shown, with where each part came from.
type Spec struct {
	Context, Output, Vision, Reasoning SpecPart
	Entry                              Entry
}

// SpecRow is one model the user gave a spec, as `magpie model specs` lists
// it: each part as they set it, "" where they set none.
type SpecRow struct {
	Key                                string
	Context, Output, Vision, Reasoning string
	// Gone: no provider of that id is there any more
	Gone bool
}

func ResetModelSpec(ref string) ([]string, error) {
	r := strings.TrimPrefix(strings.TrimSpace(ref), "magpie/")
	if IsGroupRef(r) {
		return nil, errors.New("that is a routing group, not a provider's model")
	}
	pid, model, ok := strings.Cut(r, "/")
	if !ok || pid == "" || model == "" {
		return nil, fmt.Errorf("name a model as provider/model, not %q", ref)
	}
	s := settings.Load()
	var p *Provider
	key := goneSpecKey(r)
	if key == "" {
		if found, err := Find(pid); err == nil {
			p, pid = found, found.ID
		}
		key = pid + "/" + model
	}
	var gone []string
	if _, ok := s.ModelOutputs[key]; ok {
		delete(s.ModelOutputs, key)
		gone = append(gone, "output")
	}
	if _, ok := s.ModelImages[key]; ok {
		delete(s.ModelImages, key)
		gone = append(gone, "vision")
	}
	_, narrowed := s.ModelEfforts[key]
	if narrowed || s.ModelReasonless[key] || len(s.ModelEffortOverrides[key]) > 0 {
		delete(s.ModelEfforts, key)
		delete(s.ModelReasonless, key)
		delete(s.ModelEffortOverrides, key)
		gone = append(gone, "reasoning")
	}
	if len(gone) > 0 {
		if err := settings.Save(s); err != nil {
			return nil, err
		}
	}
	if p != nil {
		dropped, err := DropContext(*p, model) // its Save tells the agents
		if err != nil {
			return gone, touchedIf(len(gone) > 0, err)
		}
		if dropped {
			return append([]string{"context"}, gone...), nil
		}
	}
	return gone, touchedIf(len(gone) > 0, nil)
}

func SetModelSpec(ref string, c SpecChange) error {
	_, err := ChangeModelSpec(ref, c)
	return err
}

func ChangeModelSpec(ref string, c SpecChange) (bool, error) {
	var did bool
	err := setModelSpec(ref, c, &did)
	return did, err
}

func setModelSpec(ref string, c SpecChange, did *bool) error {
	if c.Empty() {
		return errors.New("say what to change: --context, --output, --vision, --reasoning or --reasoning-override")
	}
	if c.Reasoning != nil && c.ReasoningOverride != nil {
		return errors.New("set --reasoning and --reasoning-override separately")
	}
	r := strings.TrimPrefix(strings.TrimSpace(ref), "magpie/")
	if strings.HasPrefix(r, settings.AnyProvider) {
		// a window or a vision answer is one provider's serving of a
		// model, not the model's own: two relays serve one model at two
		// windows, and a price's "*/<model>" has no such reading here
		return fmt.Errorf("a spec is one provider's model: name it as provider/model, not %q", ref)
	}
	for _, n := range []*int{c.Context, c.Output} {
		if n != nil && *n < 0 {
			return fmt.Errorf("a number of tokens is not %d", *n)
		}
	}
	setting := c.Context != nil && *c.Context > 0 || c.Output != nil && *c.Output > 0 ||
		c.Vision != nil && !isAuto(*c.Vision) || c.Reasoning != nil && !isAuto(*c.Reasoning) ||
		c.ReasoningOverride != nil && !isAuto(*c.ReasoningOverride)
	if key := goneSpecKey(r); key != "" && !setting {
		changed, err := dropGoneSpec(key, c)
		*did = changed
		return touchedIf(changed, err)
	}
	p, model, err := splitRef(ref)
	if err != nil {
		return err
	}
	every := model == "*"
	if every && (c.Vision != nil || c.Reasoning != nil || c.ReasoningOverride != nil) {
		return fmt.Errorf("vision and reasoning are set one model at a time, as a provider's models differ in them; %s takes --context and --output", p.ID+"/*")
	}
	if setting && !every && !p.serves(model) {
		return fmt.Errorf("%s has no model %s (magpie provider %s lists them)", p.ID, model, p.ID)
	}
	key := p.ID + "/" + model
	if c.Output != nil {
		if err := settings.CheckModelKey("an output limit", key); err != nil {
			return err
		}
	}
	var images *bool
	if c.Vision != nil {
		if images, err = ParseVision(*c.Vision); err != nil {
			return err
		}
	}
	var levels []string
	var off bool
	if c.Reasoning != nil {
		if levels, off, err = p.ParseLevels(model, *c.Reasoning); err != nil {
			return err
		}
		if _, err := keptEfforts(p, model, levels); err != nil {
			return err
		}
	}
	if c.ReasoningOverride != nil {
		levels, off, err = p.parseLevels(nil, model, *c.ReasoningOverride)
		if err != nil {
			return err
		}
		if off {
			return errors.New("use none as a reasoning level, auto to clear the override, or --reasoning off to omit reasoning fields")
		}
		levels = effortsKept(nil, levels)
	}

	// every part is good: write them
	changed, saved := false, false
	if c.Output != nil {
		ch, err := setOutput(key, *c.Output)
		if err != nil {
			return touchedIf(changed, err)
		}
		changed = changed || ch
	}
	if c.Vision != nil {
		ch, err := setModelImage(key, images)
		if err != nil {
			return touchedIf(changed, err)
		}
		changed = changed || ch
	}
	if c.Reasoning != nil {
		var ch bool
		if off {
			ch, err = setModelReasonless(key, true)
		} else {
			// levels given, or none for auto, also take back an "off"
			ch, err = setModelEfforts(key, levels)
		}
		if err != nil {
			return touchedIf(changed, err)
		}
		changed = changed || ch
	}
	if c.ReasoningOverride != nil {
		ch, err := setEffortOverride(key, levels)
		if err != nil {
			return touchedIf(changed, err)
		}
		changed = changed || ch
	}
	if c.Context != nil {
		// the provider's Save tells the agents itself, after the settings
		// above are written
		if *c.Context > 0 && p.Contexts[model] != *c.Context {
			err = SetContext(*p, model, *c.Context)
			saved = err == nil
		} else if *c.Context == 0 {
			saved, err = DropContext(*p, model)
		}
		if err != nil {
			return touchedIf(changed, err)
		}
	}
	*did = changed || saved
	return touchedIf(changed && !saved, nil)
}

func isAuto(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case Auto, "default", "reset":
		return true
	}
	return false
}

func ParseVision(v string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "on", "yes", "true", "1":
		return new(true), nil
	case "off", "no", "false", "0":
		return new(false), nil
	case Auto, "default", "reset":
		return nil, nil
	}
	return nil, fmt.Errorf("vision is on, off or auto, not %q", v)
}

func setOutput(key string, n int) (bool, error) {
	s := settings.Load()
	if n == 0 {
		if _, ok := s.ModelOutputs[key]; !ok {
			return false, nil
		}
		delete(s.ModelOutputs, key)
	} else {
		if s.ModelOutputs[key] == n {
			return false, nil
		}
		if s.ModelOutputs == nil {
			s.ModelOutputs = map[string]int{}
		}
		s.ModelOutputs[key] = n
	}
	return true, settings.Save(s)
}

func (c SpecChange) Empty() bool {
	return c.Context == nil && c.Output == nil && c.Vision == nil && c.Reasoning == nil && c.ReasoningOverride == nil
}
